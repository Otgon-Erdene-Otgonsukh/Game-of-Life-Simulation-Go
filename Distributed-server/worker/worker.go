package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/rpc"
)

type WorkRequest struct {
	World         [][]byte
	StartY, EndY  int
	Height, Width int
}

type WorkResponse struct {
	ChangedWorld [][]byte
}

type KillRequest struct {
}

type KillResponse struct {
}

var shutDown = make(chan bool, 1)

func makeWorld(height, width int) [][]byte {
	world := make([][]byte, height)
	for i := range world {
		world[i] = make([]byte, width)
	}
	return world
}

func updateBoard(startY, endY, width int, oldWorld [][]byte) ([][]byte, error) {

	if  width <= 0 || oldWorld == nil {
		var empty [][]byte
		return empty, errors.New("error")
	}

	updatedWorld := makeWorld(endY-startY, width)
	maskW := width - 1 // only horizontal wrapping needed 

	for y := startY; y < endY; y++ {
		for x := 0; x < width; x++ {

			aliveNeigh := 0

			
			if oldWorld[y+1][x] != 0 { // bottom
				aliveNeigh += 1
			}
			if oldWorld[y-1][x] != 0 { // top
				aliveNeigh += 1
			}

			
			if oldWorld[y][(x-1)&maskW] != 0 { // left
				aliveNeigh += 1
			}
			if oldWorld[y][(x+1)&maskW] != 0 { // right
				aliveNeigh += 1
			}

			// Diagonal neighbors: vertical direct, horizontal masked
			if oldWorld[y+1][(x+1)&maskW] != 0 { // bottom right
				aliveNeigh += 1
			}
			if oldWorld[y-1][(x+1)&maskW] != 0 { // top right
				aliveNeigh += 1
			}
			if oldWorld[y+1][(x-1)&maskW] != 0 { // bottom left
				aliveNeigh += 1
			}
			if oldWorld[y-1][(x-1)&maskW] != 0 { // top left
				aliveNeigh += 1
			}

			if oldWorld[y][x] == 255 {
				if aliveNeigh < 2 || aliveNeigh > 3 {
					updatedWorld[y-startY][x] = 0
				} else {
					updatedWorld[y-startY][x] = 255
				}
			}

			if oldWorld[y][x] == 0 {
				if aliveNeigh == 3 {
					updatedWorld[y-startY][x] = 255
				} else {
					updatedWorld[y-startY][x] = 0
				}
			}

		}
	}

	return updatedWorld, nil
}

type WorkOperation struct{} // interface

func (w *WorkOperation) EvolveWorld(req WorkRequest, res *WorkResponse) (err error) {
	res.ChangedWorld, err = updateBoard(req.StartY, req.EndY, req.Width, req.World)
	if err != nil {
		return errors.New("error")
	}
	return
}

func (w *WorkOperation) ShutDown(req KillRequest, res *KillResponse) (err error) {
	shutDown <- true
	return
}

func main() {
	flg := flag.String("port", ":3000", "Port to listen on")
	flag.Parse()

	rpc.Register(&WorkOperation{})

	listener, err := net.Listen("tcp", *flg)
	if err != nil {
		fmt.Println("Failed to listen on: ", *flg)
		return
	}

	go func() {
		for {
			conn, err := listener.Accept()

			if err != nil {
				fmt.Println("Worker node is shut down.")
				break
			}

			go rpc.ServeConn(conn)
		}
	}()

	<-shutDown
	fmt.Println("Worker shutdown initiated.")
	listener.Close()
}
