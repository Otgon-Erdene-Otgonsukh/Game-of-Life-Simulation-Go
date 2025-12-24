package main

import (
	"flag"
	"fmt"
	"net"
	"net/rpc"
	"sync"
)

type Response struct {
	UpdatedWorld [][]byte
}

type Request struct {
	Height, Width int
	Turn          int
	Oldworld      [][]byte
	WorkerNum     int
}

type AliveRequest struct {
}

type AliveResponse struct {
	CompletedTurns int
	AliveCellCount int
}

type SaveRequest struct {
}

type SaveResponse struct {
	CurrentWorld  [][]byte
	CompletedTurn int
}

type KillRequest struct {
}

type KillResponse struct {
}

type PauseRequest struct {
}

type PauseResponse struct {
	CurrentTurn  int
	CurrentWorld [][]byte
}

type UnPauseRequest struct {
}

type UnPauseResponse struct {
	CompletedTurn int
}

type WorkRequest struct {
	World        [][]byte
	StartY, EndY int
	Width        int
}

type WorkResponse struct {
	ChangedWorld [][]byte
}

var ( // global variables for ease of access for AiveCellNum rpc call
	mutex         sync.RWMutex
	currentWorld  [][]byte
	worldHeight   int
	worldWidth    int
	turnCompleted int
	workerNum     int
	clients       []*rpc.Client
	paused        bool
	killSignal    bool
	quitSignal    bool
)
var shutDown = make(chan bool, 1)
var unpause = make(chan bool, 1)

var WorkerHandler = "WorkOperation.EvolveWorld"
var WorkerShutDownHandler = "WorkOperation.ShutDown"

func countAliveCells(height, width int, currWorld [][]byte) int {
	aliveCellNum := 0
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if currWorld[y][x] == 255 {
				aliveCellNum++
			}
		}
	}
	return aliveCellNum
}

func worker(req WorkRequest, res *WorkResponse, client *rpc.Client, ch chan [][]byte) {
	client.Call(WorkerHandler, req, res)
	ch <- res.ChangedWorld
}

type UpdateWorldOperation struct{} //~interface

// the response has to be a pointer because the server operation must have a way to modify the underlying response object the client creates when requesting RPC.
// by passing a pointer, the server operation can directly modify the response object and not just a local copy.
func (u *UpdateWorldOperation) UpdateWorld(req Request, res *Response) (err error) {
	// Resetting global variables to avoid any leftover variables for new client
	mutex.Lock() // just to be safe

	// Close old client connections to prepare for new controller conenction
	for i := 0; i < len(clients); i++ {
		if clients[i] != nil {
			clients[i].Close()
		}
	}

	// Reset global variables
	clients = []*rpc.Client{}
	worldHeight = req.Height
	worldWidth = req.Width
	currentWorld = req.Oldworld
	turnCompleted = 0
	workerNum = req.WorkerNum
	paused = false
	killSignal = false
	quitSignal = false
	unpause = make(chan bool, 1)

	// Reconnect or connect to workers
	client1, _ := rpc.Dial("tcp", "localhost:3003")
	client2, _ := rpc.Dial("tcp", "localhost:3002")
	//client3, _ := rpc.Dial("tcp", "localhost:3003")
	//client4, _ := rpc.Dial("tcp", "35.174.19.225:3000")
	//client5, _ := rpc.Dial("tcp", "100.24.122.23:3000")
	//client6, _ := rpc.Dial("tcp", "44.197.112.181:3000")
	//client7, _ := rpc.Dial("tcp", "3.236.109.214:3000")

	clients = append(clients, client1, client2)
	mutex.Unlock()

	split := worldHeight / workerNum

	workerChannels := make([]chan [][]byte, workerNum)

	for i := 0; i < workerNum; i++ {
		workerChannels[i] = make(chan [][]byte)
	}

	for t := 0; t < req.Turn; t++ {

		var newWorld [][]byte

		for i := 0; i < workerNum; i++ {

			var neededWorld [][]byte

			if i == workerNum-1 { // giving the last worker the remainder rows added
				startY := split * i

				// Special case of single worker (both first and last)
				if i == 0 {
					neededWorld = append(neededWorld, currentWorld[worldHeight-1]) // bottom row wraps to top
					neededWorld = append(neededWorld, currentWorld[startY:worldHeight]...)
					neededWorld = append(neededWorld, currentWorld[0]) // top row wraps to bottom
				} else {
					neededWorld = append(neededWorld, currentWorld[startY-1])
					neededWorld = append(neededWorld, currentWorld[startY:worldHeight]...)
					neededWorld = append(neededWorld, currentWorld[0])
				}

				workerChannels = append(workerChannels, make(chan [][]byte))
				workerReq := WorkRequest{World: neededWorld, StartY: 1, EndY: len(neededWorld) - 1, Width: worldWidth}
				workerRes := new(WorkResponse)
				go worker(workerReq, workerRes, clients[i], workerChannels[i])
				continue
			}

			startY := split * i
			endY := split * (i + 1)

			if startY == 0 {
				neededWorld = append(neededWorld, currentWorld[worldHeight-1]) // add the bottom row at the top
				neededWorld = append(neededWorld, currentWorld[startY:endY]...)
				neededWorld = append(neededWorld, currentWorld[endY])
			} else if endY == worldHeight {
				neededWorld = append(neededWorld, currentWorld[startY-1])
				neededWorld = append(neededWorld, currentWorld[startY:endY]...)
				neededWorld = append(neededWorld, currentWorld[0]) // add top row at the bottom
			} else {
				neededWorld = append(neededWorld, currentWorld[startY-1:endY+1]...)
			}

			workerChannels = append(workerChannels, make(chan [][]byte))
			workerReq := WorkRequest{World: neededWorld, StartY: 1, EndY: len(neededWorld) - 1, Width: worldWidth}
			workerRes := new(WorkResponse)
			go worker(workerReq, workerRes, clients[i], workerChannels[i])
		}

		for i := 0; i < workerNum; i++ {
			newWorld = append(newWorld, <-workerChannels[i]...)
		}

		// Check for any disrupt signal before updating the global world and turn to avoid any processing after pausing  

		mutex.Lock() // assigning signals to a variable to avoid busy waiting
		shouldQuitafter := quitSignal
		shouldKillafter := killSignal
		mutex.Unlock()

		if shouldQuitafter || shouldKillafter {
			break // Exit loop gracefully (hopefully...)
		}

		mutex.Lock() // use a variable to prevent reading from critical resource and blocking on a channel while holding the lock
		shouldPauseafter := paused
		mutex.Unlock()

		if shouldPauseafter {
			<-unpause // block here and wait for unpause
		}
		mutex.Lock()
		currentWorld = newWorld
		turnCompleted = t + 1
		mutex.Unlock()
	}

	// Set the final world in the response
	mutex.RLock()
	res.UpdatedWorld = currentWorld
	mutex.RUnlock()

	return

}

func (u *UpdateWorldOperation) AliveCellNum(req AliveRequest, res *AliveResponse) (err error) {

	mutex.RLock()
	res.AliveCellCount = countAliveCells(worldHeight, worldWidth, currentWorld)
	res.CompletedTurns = turnCompleted
	mutex.RUnlock()

	return
}

func (u *UpdateWorldOperation) SaveWorld(req SaveRequest, res *SaveResponse) (err error) {

	mutex.RLock()
	res.CurrentWorld = currentWorld
	res.CompletedTurn = turnCompleted
	mutex.RUnlock()

	return
}

func (u *UpdateWorldOperation) ShutDown(req KillRequest, res *KillResponse) (err error) {
	shutDown <- true
	return
}

func (u *UpdateWorldOperation) ShutDownWorkers(req KillRequest, res *KillResponse) (err error) {
	// Set kill signal to stop UpdateWorld loop and prevent calling RPC to a dead server
	mutex.Lock()
	killSignal = true
	mutex.Unlock()

	for i := 0; i < workerNum; i++ {
		clients[i].Call(WorkerShutDownHandler, KillRequest{}, new(KillResponse))
	}
	return
}

func (u *UpdateWorldOperation) Quit(req KillRequest, res *KillResponse) (err error) {
	// Set quit signal to stop UpdateWorld loop when controller quits
	mutex.Lock()
	quitSignal = true
	mutex.Unlock()
	return
}

func (u *UpdateWorldOperation) Pause(req PauseRequest, res *PauseResponse) (err error) {
	mutex.Lock()
	paused = true
	mutex.Unlock()

	mutex.RLock()
	res.CurrentTurn = turnCompleted
	res.CurrentWorld = currentWorld
	mutex.RUnlock()

	return
}

func (u *UpdateWorldOperation) UnPause(req UnPauseRequest, res *UnPauseResponse) (err error) {

	mutex.RLock()
	res.CompletedTurn = turnCompleted
	mutex.RUnlock()

	mutex.Lock()
	paused = false
	mutex.Unlock()

	unpause <- true

	return
}

func main() {
	flg := flag.String("port", ":3000", "Port to listen on")
	flag.Parse()

	rpc.Register(&UpdateWorldOperation{})

	listener, err := net.Listen("tcp", *flg)
	if err != nil {
		fmt.Printf("Failed to listen on %s: ", *flg)
		return
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				fmt.Println("Broker is shut down.")
				break // exit loop when listener is closed
			}
			go rpc.ServeConn(conn)
		}
	}()

	<-shutDown // block until shutdown signal is recieved to keep the server running as long as there is no shutdown.
	fmt.Println("Broker Shutdown initiated.")
	listener.Close()
}
