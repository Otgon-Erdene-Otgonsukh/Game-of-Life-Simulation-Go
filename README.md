# Game of Life simulation with linux SDL in Go

<p><img src="https://github.com/user-attachments/assets/3628d9a1-6e1f-47b6-b4af-895ecfea3c3f" width="300"/></p>

## Description
This project is derived from a concurrent programming coursework given in the second year course "Computer Systems A" in University of Bristol. The project setup and the `go.mod` files were created by the teaching unit of the course and should not be credited to me. The part i have written and implemented is the main game of logic for the `Concurrent-version` and the server code and the broker code for the `Distributed-version` and `Distributed-server`. The rest is credited to the staff at University of Bristol.

Various sized pgm images are used as the input to the game of life process and the pixels of the image is of two possible values: `0` for dead cells and `255` for alive cells. Additional sized pgm images that only contain 0 or 255 valued pixels can be added to their respective `/images` directory to be evolved and visualized.


### Concurrent-version
The concurrent implementation which can be found in `/Concurrent-version` directory is an implementation of the game of life logic that utilizes go routines to split up the input `pgm` images for faster processing. The main logic is located in `/gol/distributor.go` and the overall process is as follows:

- Read the input image and convert it to slice of slices/matrix.
- The game world is split up into sections that are assigned to go routines/workers.
- Each worker evolves its section using the game of life logic.
- The result of the workers are gathered and assembled.
- The assembled world is passed onto the next turn of the game.
- After all turn is completed, the final world is saved as a `pgm` image in `/out` folder.

To run the visualization with linux SDL, navigate to `/Concurrent-version`, and in the root folder, run the following command:

``` sh
go run . 
```
This will open up a SDL window that shows the evolution of the initial world through each turn. There are certain flags you can provide to the above command to use different images, turn amount and thread count. For example: 
``` sh
go run . -t 16 -w 256 -h 256 -turns 10000
```
The above command will run the simulation on a 256x256 image using 16 threads/workers over 10000 turns.

### Keyboard commands
You can interact with the simulation using simple keyboard inputs. These include

- Pausing (P)
- Saving (S)
- Quitting (Q)

P will pause the simulation process, S will save the current world when the key is pressed as an image to the `/out` folder so you can observe the world state at that moment in time. Q will save the final world state as an image and will close the SDL window and terminate the simulation. Also in the terminal, messages about the completed turns and alive cell counts are printed every 2 seconds for some additional information.

### Distributed version
The distributed version utilizes remote machines that runs the `Distributed-server/worker/worker.go` program which are the go routines/workers in the context of the concurrent-version. These machines could be aws ec2 instances or just another machine that is running the worker source code. 

The game process starts from the `/gol/distributor.go` which established connection to the broker (`Distributed-server/gol-logic/broker/broker.go`) using the `rpc` go package to start a server on the broker and worker and offering function services for the distributor. 

The current implementation of the distributed version does not offer visualization with SDL and only displays an empty SDL window but you can still interact with the process using the keyboard mentioned above with the additional ones such as `K` command which shuts down the broker server and the remote worker servers thus terminating the evolving process.

#### Steps to run the distributed version
First, you need to define how many remote workers that are to be used in `gol/distributor.go` on line 118:

``` go
req := Request{Height: p.ImageHeight, Width: p.ImageWidth, Turn: p.Turns, Oldworld: worldSlice, WorkerNum: 2}
```

The source code expects the broker to be run locally on port 3000 but can changed to a remote address.

After that, the worker servers need to be started on their own remote machines. This can be done by simply running: 
``` sh
go run worker.go
```
Now the broker code needs to be changed to connect to the remote workers using their respective network addresses. To do that the lines `132 - 138` need to be changed to use the addresses of the remote workers and however many they are.

After defining the worker addresses in the broker code, run the broker with the command:

``` sh
go run broker.go
```

Now finally navigate to `/Distributed-version` and run:

``` sh
go run .
```
This will open up a black SDL window but the alive cell count and turn count information is still printed to the terminal and you can interact with the process with the available keyboard commands.

If you get bored, then you can simply click `K` to shut down the distributed system components and terminate the process.

### Potential Improvements 
The RPC latency can be significantly improved if the broker, rather than calling the workers each turn, just passes the turn number to the worker. This approach will reduce the number of RPC calls by turn-fold but requires more complex synchronization to ensure all the workers progress at the same pace. 


#### Fault tolerance
Also, the current implementation does not allow for resuming the gol process when a new visualization starts after the previous one ended by hitting `Q`. The broker and the workers simply stop processing and remain idle until the next controller connects and resets the state. In case of random connection failure on the controller side, a form of fault tolerance where possible disconnections are taken into account would be beneficial towards the reliability of the distributed system. The same can be applied for the workers where some experience connection loss, the world can still be processed, though with just a smaller number of working nodes.

## Developer Instructions
If you want to tweak certain logics or improve the performance of either versions, or just want to run it locally, clone the repository by running: 

``` sh
git clone git@github.com:Otgon-Erdene-Otgonsukh/Game-of-Life-Simulation-Go.git
```

> [!IMPORTANT]
> Make sure that the project folder is located in a WSL environment or a pure linux machine to ensure SDL works.

Install `go` if you have not <a href="https://go.dev/dl/">here</a> and then running: 
``` sh
tar -C /usr/local -xzf go1.25.5.linux-amd64.tar.gz
```
and set the PATH environment variable with:
``` sh
export PATH=$PATH:/usr/local/go/bin
```
and finally checking if the installation was successful with:
``` sh
go version
```
### Benchmarking
Both versions include a simple benchmarking file that runs the simulation with various images and thread counts over a defined turn count. You can enrich these benchmarking codes to be more in-depth or simply check how the implementation performs in both versions by running: 

``` go
go test -bench=. 
```
or by using the built-in runners of your IDE without using terminal commands.



