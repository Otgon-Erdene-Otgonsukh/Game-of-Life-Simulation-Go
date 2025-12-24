package gol

import (
	"fmt"
	"time"
	"uk.ac.bris.cs/gameoflife/util"
)

type distributorChannels struct {
	events     chan<- Event     //send only
	ioCommand  chan<- ioCommand //send only
	ioIdle     <-chan bool
	ioFilename chan<- string //send only
	ioOutput   chan<- uint8  //send only
	ioInput    <-chan uint8
	keyPress   <-chan rune
}

func makeWorld(height, width int) [][]byte {
	world := make([][]byte, height)
	for i := range world {
		world[i] = make([]byte, width)
	}
	return world
}

func aliveCellSliceHelper(height, width int, updatedWorld [][]byte) []util.Cell {
	aliveCellSlice := []util.Cell{}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if updatedWorld[y][x] == 255 {
				aliveCellSlice = append(aliveCellSlice, util.Cell{X: x, Y: y})
			}
		}
	}
	return aliveCellSlice
}

func gameLogic(startY, finY, height, width int, currentWorld [][]byte, changedCells []util.Cell) ([][]byte, []util.Cell) {

	newWorld := makeWorld(finY-startY, width)
	maskH := height - 1 
	maskW := width - 1 

	for y := startY; y < finY; y++ {
		for x := 0; x < width; x++ {

			aliveNeigh := 0

			if currentWorld[(y+1)&maskH][x] != 0 { //top
				aliveNeigh += 1
			}
			if currentWorld[(y-1)&maskH][x] != 0 { //bottom
				aliveNeigh += 1
			}
			if currentWorld[y][(x-1)&maskW] != 0 { //left
				aliveNeigh += 1
			}
			if currentWorld[y][(x+1)&maskW] != 0 { //right
				aliveNeigh += 1
			}
			if currentWorld[(y+1)&maskH][(x+1)&maskW] != 0 { //bottom right
				aliveNeigh += 1
			}
			if currentWorld[(y-1)&maskH][(x+1)&maskW] != 0 { //top right
				aliveNeigh += 1
			}
			if currentWorld[(y+1)&maskH][(x-1)&maskW] != 0 { //bottom left
				aliveNeigh += 1
			}
			if currentWorld[(y-1)&maskH][(x-1)&maskW] != 0 { //top left
				aliveNeigh += 1
			}

			if currentWorld[y][x] == 255 {
				if aliveNeigh < 2 || aliveNeigh > 3 {
					newWorld[y-startY][x] = 0
					changedCells = append(changedCells, util.Cell{X: x, Y: y})
				} else {
					newWorld[y-startY][x] = 255
				}
			}

			if currentWorld[y][x] == 0 {
				if aliveNeigh == 3 {
					newWorld[y-startY][x] = 255
					changedCells = append(changedCells, util.Cell{X: x, Y: y})
				} else {
					newWorld[y-startY][x] = 0
				}
			}

		}
	}
	currentWorld = newWorld
	return currentWorld, changedCells
}

func worker(begY, endY, worldHeight, worldWitdth int, chanWorld chan [][]byte, currentWorld [][]byte, changedCellChan chan []util.Cell) {
	changedCells := []util.Cell{}
	changedWorld, cells := gameLogic(begY, endY, worldHeight, worldWitdth, currentWorld, changedCells)

	chanWorld <- changedWorld
	changedCellChan <- cells
}

// distributor divides the work between workers and interacts with other goroutines.
func distributor(p Params, c distributorChannels) {

	// TODO: Create a 2D slice to store the world.
	worldSlice := makeWorld(p.ImageHeight, p.ImageWidth)
	workerChannels := []chan [][]byte{}
	changedCellsChannels := []chan []util.Cell{}

	for i := 0; i < p.Threads; i++ {
		workerChannels = append(workerChannels, make(chan [][]byte))
		changedCellsChannels = append(changedCellsChannels, make(chan []util.Cell))
	}

	fileName := fmt.Sprintf("%dx%d", p.ImageWidth, p.ImageHeight)

	turn := 0

	// Need to report the alive cell to CellFlipped events before the first StateChange event
	c.ioCommand <- ioInput
	c.ioFilename <- fileName

	for y := 0; y < p.ImageHeight; y++ {
		for x := 0; x < p.ImageWidth; x++ {
			worldSlice[y][x] = <-c.ioInput
			if worldSlice[y][x] == 255 {
				c.events <- CellFlipped{CompletedTurns: turn, Cell: util.Cell{X: x, Y: y}}
			}
		}
	}
	
	// First StateChange event
	c.events <- StateChange{turn, Executing}

	// Ticker
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// TODO: Execute all turns of the Game of Life. (main game of life logic goes here)
	split := p.ImageHeight / p.Threads
	remainder := p.ImageHeight - split*p.Threads

	for t := 0; t < p.Turns; t++ {
		// Launch workers for this turn
		var workerResultWorld [][]byte
		var changedCellsCombined []util.Cell

		for i := 0; i < p.Threads; i++ {
			if (i == p.Threads-1) && (remainder != 0) {
				go worker(i*split, p.ImageHeight, p.ImageHeight, p.ImageWidth, workerChannels[i], worldSlice, changedCellsChannels[i])
			} else {
				go worker(i*split, (i+1)*split, p.ImageHeight, p.ImageWidth, workerChannels[i], worldSlice, changedCellsChannels[i])
			}
		}

		// Collect results from all workers
		for i := 0; i < p.Threads; i++ {
			workerResultWorld = append(workerResultWorld, <-workerChannels[i]...)
			changedCellsCombined = append(changedCellsCombined, <-changedCellsChannels[i]...)
		}

		// Update world
		worldSlice = workerResultWorld
		turn++

		// Send turn events
		c.events <- CellsFlipped{CompletedTurns: turn, Cells: changedCellsCombined}
		c.events <- TurnComplete{CompletedTurns: turn}

		// Check for ticker and keyboard events after world has fully updated for this turn
		select {
			case <-ticker.C:
				{
					aliveCells := aliveCellSliceHelper(p.ImageHeight, p.ImageWidth, worldSlice)
					c.events <- AliveCellsCount{CompletedTurns: turn, CellsCount: len(aliveCells)}
				}
			case key := <-c.keyPress:
				{
					switch key {
					case 's':
						{
							c.ioCommand <- ioOutput
							file_name := fmt.Sprintf("%dx%dx%d", p.ImageWidth, p.ImageHeight, turn)
							c.ioFilename <- file_name
							for y := 0; y < p.ImageHeight; y++ {
								for x := 0; x < p.ImageWidth; x++ {
									c.ioOutput <- worldSlice[y][x]
								}
							}
							c.ioCommand <- ioCheckIdle
							<-c.ioIdle
							c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: file_name}
						}

					case 'q':
						{
							c.events <- FinalTurnComplete{CompletedTurns: turn, Alive: aliveCellSliceHelper(p.ImageHeight, p.ImageWidth, worldSlice)}
							c.ioCommand <- ioOutput
							file_name := fmt.Sprintf("%dx%dx%d", p.ImageWidth, p.ImageHeight, turn)
							c.ioFilename <- file_name
							for y := 0; y < p.ImageHeight; y++ {
								for x := 0; x < p.ImageWidth; x++ {
									c.ioOutput <- worldSlice[y][x]
								}
							}
							c.ioCommand <- ioCheckIdle
							<-c.ioIdle
							c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: file_name}
							c.events <- StateChange{CompletedTurns: turn, NewState: Quitting}
							close(c.events)
							return
						}

					case 'p':
						{
							c.events <- StateChange{CompletedTurns: turn, NewState: Paused}

							afterPkey := <-c.keyPress
							switch afterPkey {
							case 'p':
								c.events <- StateChange{CompletedTurns: turn, NewState: Executing}

							case 's':
								{
									c.ioCommand <- ioOutput
									file_name := fmt.Sprintf("%dx%dx%d", p.ImageWidth, p.ImageHeight, turn)
									c.ioFilename <- file_name
									for y := 0; y < p.ImageHeight; y++ {
										for x := 0; x < p.ImageWidth; x++ {
											c.ioOutput <- worldSlice[y][x]
										}
									}
									c.ioCommand <- ioCheckIdle
									<-c.ioIdle
									c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: file_name}
								}
							case 'q':
								{
									c.events <- FinalTurnComplete{CompletedTurns: turn, Alive: aliveCellSliceHelper(p.ImageHeight, p.ImageWidth, worldSlice)}
									c.ioCommand <- ioOutput
									file_name := fmt.Sprintf("%dx%dx%d", p.ImageWidth, p.ImageHeight, turn)
									c.ioFilename <- file_name
									for y := 0; y < p.ImageHeight; y++ {
										for x := 0; x < p.ImageWidth; x++ {
											c.ioOutput <- worldSlice[y][x]
										}
									}
									c.ioCommand <- ioCheckIdle
									<-c.ioIdle
									c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: file_name}
									c.events <- StateChange{CompletedTurns: turn, NewState: Quitting}
									close(c.events)
									return
								}
							}
						}
					}
				}
			default:
				{
					//do nothing and proceed to next turn.
				}
			}
	}

	// extracting alive cells from the final result world
	aliveCellSlice := aliveCellSliceHelper(p.ImageHeight, p.ImageWidth, worldSlice)

	// TODO: Report the final state using FinalTurnCompleteEvent.
	c.events <- FinalTurnComplete{CompletedTurns: turn, Alive: aliveCellSlice}

	// sending a command to io to notify it to write and create pgm image of the final result.
	c.ioCommand <- ioOutput
	c.ioFilename <- fmt.Sprintf("%dx%dx%d", p.ImageWidth, p.ImageHeight, turn)
	for y := 0; y < p.ImageHeight; y++ {
		for x := 0; x < p.ImageWidth; x++ {
			c.ioOutput <- worldSlice[y][x]
		}
	}

	// Make sure that the Io has finished any output before exiting.
	c.ioCommand <- ioCheckIdle
	<-c.ioIdle

	c.events <- StateChange{turn, Quitting}

	// Close the channel to stop the SDL goroutine gracefully. Removing may cause deadlock.
	close(c.events)
}
