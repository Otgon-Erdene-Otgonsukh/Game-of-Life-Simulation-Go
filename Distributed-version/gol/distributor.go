package gol

import (
	"fmt"
	"net/rpc"
	"time"
	"uk.ac.bris.cs/gameoflife/util"
)

var UpdateWorldHandler = "UpdateWorldOperation.UpdateWorld"
var AliveCellHandler = "UpdateWorldOperation.AliveCellNum"
var SaveHandler = "UpdateWorldOperation.SaveWorld"
var KillHandler = "UpdateWorldOperation.ShutDown"
var PauseHandler = "UpdateWorldOperation.Pause"
var UnPauseHandler = "UpdateWorldOperation.UnPause"
var WorkerShutHandler = "UpdateWorldOperation.ShutDownWorkers"
var QuitHandler = "UpdateWorldOperation.Quit"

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

type distributorChannels struct {
	events     chan<- Event
	ioCommand  chan<- ioCommand
	ioIdle     <-chan bool
	ioFilename chan<- string
	ioOutput   chan<- uint8
	ioInput    <-chan uint8
	keyPresses <-chan rune
}

func makeWorld(height, width int) [][]byte {
	world := make([][]byte, height)
	for i := range world {
		world[i] = make([]byte, width)
	}
	return world
}

func aliveCells(height, width int, finalWorld [][]byte) []util.Cell {
	aliveCells := []util.Cell{}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if finalWorld[y][x] == 255 {
				aliveCells = append(aliveCells, util.Cell{X: x, Y: y})
			}
		}
	}
	return aliveCells
}

func distributor(p Params, c distributorChannels) {

	// TODO: Create a 2D slice to store the world.
	worldSlice := makeWorld(p.ImageHeight, p.ImageWidth)

	turn := 0
	c.events <- StateChange{turn, Executing}
	turn = p.Turns //to be changed when pausing and stuff is added

	// populate world
	fileName := fmt.Sprintf("%dx%d", p.ImageWidth, p.ImageHeight)
	c.ioCommand <- ioInput
	c.ioFilename <- fileName

	for y := 0; y < p.ImageHeight; y++ {
		for x := 0; x < p.ImageWidth; x++ {
			worldSlice[y][x] = <-c.ioInput
		}
	}
	// TODO: Execute all turns of the Game of Life using RPC.
	client, _ := rpc.Dial("tcp", "localhost:3000") // connect to the locally hosted broker
	req := Request{Height: p.ImageHeight, Width: p.ImageWidth, Turn: p.Turns, Oldworld: worldSlice, WorkerNum: 2}
	res := new(Response)

	ticker := time.NewTicker(2 * time.Second)

	// channels to handle q command and stop ticker
	quit := make(chan bool)
	stopTicker := make(chan bool)
	updateComplete := make(chan bool)
	killCommand := make(chan bool)

	// Start goroutine to request alive cells every 2 seconds and handle key presses
	go func() { // anonymous function declaration
		for {
			select {
			case <-ticker.C:
				{
					aliveReq := AliveRequest{}
					aliveRes := new(AliveResponse)
					client.Call(AliveCellHandler, aliveReq, aliveRes)
					c.events <- AliveCellsCount{CompletedTurns: aliveRes.CompletedTurns, CellsCount: aliveRes.AliveCellCount}
				}
			case key := <-c.keyPresses:
				{
					switch key {
					case 's':
						{
							saveReq := SaveRequest{}
							saveRes := new(SaveResponse)
							client.Call(SaveHandler, saveReq, saveRes)
							currentWorld := saveRes.CurrentWorld
							c.ioCommand <- ioOutput
							finalFileName := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, saveRes.CompletedTurn)
							c.ioFilename <- finalFileName
							for y := 0; y < p.ImageHeight; y++ {
								for x := 0; x < p.ImageWidth; x++ {
									c.ioOutput <- currentWorld[y][x]
								}
							}
							c.ioCommand <- ioCheckIdle
							<-c.ioIdle
							c.events <- ImageOutputComplete{CompletedTurns: saveRes.CompletedTurn, Filename: finalFileName}
						}
					case 'q':
						{
							// stop broker
							quitReq := KillRequest{}
							quitRes := new(KillResponse)
							client.Call(QuitHandler, quitReq, quitRes)
							quit <- true
						}
					case 'k':
						{
							killCommand <- true
						}
					case 'p':
						{
							pauseReq := PauseRequest{}
							pauseRes := new(PauseResponse)
							client.Call(PauseHandler, pauseReq, pauseRes)
							completedAtPause := pauseRes.CurrentTurn
							lastWorld := pauseRes.CurrentWorld
							c.events <- StateChange{CompletedTurns: completedAtPause, NewState: Paused}

							fmt.Println("Current turn being processed: ", completedAtPause+1)
							afterPkey := <-c.keyPresses
							switch afterPkey {
							case 'p':
								{
									unpauseReq := UnPauseRequest{}
									unpauseRes := new(UnPauseResponse)
									client.Call(UnPauseHandler, unpauseReq, unpauseRes)
									c.events <- StateChange{CompletedTurns: completedAtPause, NewState: Executing} // if pause and unpause are instantly called after each other, the updateWorld never really pauses...
									fmt.Println("Continuing.")
								}
							case 'q':
								{
									// stop broker from processing
									quitReq := KillRequest{}
									quitRes := new(KillResponse)
									client.Call(QuitHandler, quitReq, quitRes)
									quit <- true
								}
							case 's':
								{
									c.ioCommand <- ioOutput
									finalFileName := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, completedAtPause)
									c.ioFilename <- finalFileName
									for y := 0; y < p.ImageHeight; y++ {
										for x := 0; x < p.ImageWidth; x++ {
											c.ioOutput <- lastWorld[y][x]
										}
									}
									c.ioCommand <- ioCheckIdle
									<-c.ioIdle
									c.events <- ImageOutputComplete{CompletedTurns: completedAtPause, Filename: finalFileName}

									unpauseReq := UnPauseRequest{}
									unpauseRes := new(UnPauseResponse)
									client.Call(UnPauseHandler, unpauseReq, unpauseRes)
									c.events <- StateChange{CompletedTurns: unpauseRes.CompletedTurn, NewState: Executing}
									fmt.Println("Continuing.")
								}
							}
						}
					}
				}
			case <-stopTicker:
				{
					ticker.Stop()
					return
				}
			}
		}
	}()

	go func() { // anonymous go routine that calls the main logic to prevent blocking on call so that other process can happen
		client.Call(UpdateWorldHandler, req, res) // blocks until response
		updateComplete <- true
	}()

	// wait for one of the terminating signals to be recieved down the channels
	select {
	case <-updateComplete: // normal termination, the world is fully updated
		{
			stopTicker <- true
			updatedWorld := res.UpdatedWorld
			aliveCellsSlice := aliveCells(p.ImageHeight, p.ImageWidth, updatedWorld)
			c.events <- FinalTurnComplete{turn, aliveCellsSlice}

			// output the final image using IO
			c.ioCommand <- ioOutput
			finalFileName := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, turn)
			c.ioFilename <- finalFileName
			for y := 0; y < p.ImageHeight; y++ {
				for x := 0; x < p.ImageWidth; x++ {
					c.ioOutput <- updatedWorld[y][x]
				}
			}
			c.ioCommand <- ioCheckIdle
			<-c.ioIdle
			
			c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: finalFileName}
			c.events <- StateChange{turn, Quitting}
			close(c.events)
		}
	case <-quit: // the controller quits
		{
			stopTicker <- true

			saveReq := SaveRequest{}
			saveRes := new(SaveResponse)
			client.Call(SaveHandler, saveReq, saveRes)
			latestWorld := saveRes.CurrentWorld
			client.Close()

			c.events <- FinalTurnComplete{CompletedTurns: saveRes.CompletedTurn, Alive: aliveCells(p.ImageHeight, p.ImageWidth, latestWorld)}

			c.ioCommand <- ioOutput
			finalFileName := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, saveRes.CompletedTurn)
			c.ioFilename <- finalFileName
			for y := 0; y < p.ImageHeight; y++ {
				for x := 0; x < p.ImageWidth; x++ {
					c.ioOutput <- latestWorld[y][x]
				}
			}

			// check if io finished writing the image
			c.ioCommand <- ioCheckIdle
			<-c.ioIdle
			c.events <- ImageOutputComplete{CompletedTurns: saveRes.CompletedTurn, Filename: finalFileName}
			c.events <- StateChange{saveRes.CompletedTurn, Quitting}
			close(c.events)
		}
	case <-killCommand: // the controller sends a kill signal
		{
			stopTicker <- true

			saveReq := SaveRequest{}
			saveRes := new(SaveResponse)
			client.Call(SaveHandler, saveReq, saveRes)

			killReq := KillRequest{}
			killRes := new(KillResponse)

			// shut down workers first
			client.Call(WorkerShutHandler, killReq, killRes)

			// shut down server now that server RPC is not needed
			client.Call(KillHandler, killReq, killRes)

			latestWorld := saveRes.CurrentWorld

			c.events <- FinalTurnComplete{CompletedTurns: saveRes.CompletedTurn, Alive: aliveCells(p.ImageHeight, p.ImageWidth, latestWorld)}

			// output the final image using IO
			c.ioCommand <- ioOutput
			finalFileName := fmt.Sprintf("%dx%dx%d", p.ImageHeight, p.ImageWidth, saveRes.CompletedTurn)
			c.ioFilename <- finalFileName
			for y := 0; y < p.ImageHeight; y++ {
				for x := 0; x < p.ImageWidth; x++ {
					c.ioOutput <- latestWorld[y][x]
				}
			}
			c.ioCommand <- ioCheckIdle
			<-c.ioIdle

			c.events <- ImageOutputComplete{CompletedTurns: saveRes.CompletedTurn, Filename: finalFileName}
			client.Close()
			c.events <- StateChange{saveRes.CompletedTurn, Quitting}
			close(c.events)
		}
	}

	defer client.Close() // close client after distributor finishes on normal completion
}
