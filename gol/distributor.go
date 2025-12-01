package gol

//this file was made for handle the process of the game of life

import (
	"fmt"
	"sync"
	"time"

	"uk.ac.bris.cs/gameoflife/util"
)

type distributorChannels struct {
	events     chan<- Event
	ioCommand  chan<- ioCommand
	ioIdle     <-chan bool
	ioFilename chan<- string
	ioOutput   chan<- uint8
	ioInput    <-chan uint8
	keyPresses <-chan rune // handle key presses such as 'p', 's', 'q', etc.
}

// liveCount computes number of alive neighbours (toroidal wrap)
func liveCount(world [][]byte, y, x, h, w int) int {
	// Eight-grid offset table
	// 1.根据坐标(y,x)去得到它的邻居细胞的坐标（是用偏移量完成的）
	// 2.要根据偏移量得到每一个邻居细胞，并判断死活
	// 3.注意%是什么意思（为了实现平面闭环）
	offsets := [8][2]int{
		{-1, -1}, {-1, 0}, {-1, 1},
		{0, -1}, {0, 1},
		{1, -1}, {1, 0}, {1, 1},
	}
	num := 0
	// 占位符
	for _, off := range offsets {
		yy := (y + off[0] + h) % h
		xx := (x + off[1] + w) % w
		if world[yy][xx] == 255 {
			num++
		}
	}
	return num
}

// getAliveCells returns a list of coordinates of all alive cells (value 255) in the given world grid.
// 遍历
func getAliveCells(world [][]byte, w, h int) []util.Cell {
	// 1. make新建一个特殊的数据类，这里指的是cell类型的切片
	// 2. 2层for循环表示遍历world
	// 3. append 添加了存活细胞的坐标(y,x)
	// 4. 函数返回的是存储了world中所有存活细胞的坐标的切片
	cells := make([]util.Cell, 0)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if world[y][x] == 255 {
				cells = append(cells, util.Cell{X: x, Y: y})
			}
		}
	}
	return cells
}

// worker computes nextWorld for rows [startY,endY)*[startX,endX)
func worker(nextWorld, world [][]byte, startY, startX, endY, endX, h, w, turn int, wg *sync.WaitGroup, c distributorChannels) {
	defer wg.Done()
	flippedCells := make([]util.Cell, 0) // flip 翻转
	for y := startY; y < endY; y++ {     // 两层for循环进行遍历
		for x := startX; x < endX; x++ {
			n := liveCount(world, y, x, h, w)
			// 遍历子区域中的每一个细胞的坐标，调用liveCount函数去算出这一个细胞对应的邻居存活个数n

			switch {
			// Case 1: Any live cell with fewer than two live neighbours dies
			case world[y][x] == 255 && n < 2:
				nextWorld[y][x] = 0
				flippedCells = append(flippedCells, util.Cell{X: x, Y: y})

			// Case 2: Any live cell with two or three live neighbours is unaffected
			case world[y][x] == 255 && (n == 2 || n == 3):
				nextWorld[y][x] = 255

			// Case 3: Any live cell with more than three live neighbours dies
			case world[y][x] == 255 && n > 3:
				nextWorld[y][x] = 0
				flippedCells = append(flippedCells, util.Cell{X: x, Y: y})

			// Case 4: Any dead cell with exactly three live neighbours becomes alive
			case world[y][x] == 0 && n == 3:
				nextWorld[y][x] = 255
				flippedCells = append(flippedCells, util.Cell{X: x, Y: y})

			default:
				nextWorld[y][x] = 0
			}
		}
	}
	if len(flippedCells) > 0 {
		c.events <- CellsFlipped{CompletedTurns: turn, Cells: flippedCells}
		// 传递的信息是翻转细胞的坐标，存储于切片flippedCells中
	}
}

// An extra function for making a new world
func makeWorld(h, w int) [][]byte {
	world := make([][]byte, h)
	for i := range world {
		world[i] = make([]byte, w)
	}
	return world
}

// press "s" will call this function for save the world as a PGM file
func savePGM(c distributorChannels, world [][]byte, w, h, turn int, mu *sync.Mutex) {
	mu.Lock()
	copyWorld := makeWorld(h, w)
	for y := 0; y < h; y++ {
		copy(copyWorld[y], world[y])
	}
	mu.Unlock()

	c.ioCommand <- ioOutput
	filename := fmt.Sprintf("%vx%vx%v", w, h, turn)
	c.ioFilename <- filename
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c.ioOutput <- copyWorld[y][x]
		}
	}

	c.ioCommand <- ioCheckIdle
	<-c.ioIdle
	c.events <- ImageOutputComplete{CompletedTurns: turn, Filename: filename}
}

// This function runs worker to compute one turn (assume world/nextWorld exist)
// Locks should be handled by caller if needed
// This function only operates on provided slices.
func advanceOneTurn(p Params, world, nextWorld [][]byte, c distributorChannels, currentTurn int) {
	h := p.ImageHeight
	w := p.ImageWidth
	var wg sync.WaitGroup
	workingH := h / p.Threads
	workingW := w / p.Threads
	for i := 0; i < p.Threads; i++ {
		for j := 0; j < p.Threads; j++ {
			startY := i * workingH
			startX := workingW * j
			endY := startY + workingH
			endX := startX + workingW
			if i == p.Threads-1 {
				endY = h
			}
			if j == p.Threads-1 {
				endX = w
			}
			wg.Add(1)
			go worker(nextWorld, world, startY, startX, endY, endX, h, w, currentTurn, &wg, c)
		}
	}
	wg.Wait()
}

func countAlive(world [][]byte) int {
	cnt := 0
	for y := range world {
		for x := range world[y] {
			if world[y][x] == 255 {
				cnt++
			}
		}
	}
	return cnt
}

// quitSimulation handles the termination of the simulation by sending final events, saving the current world, and updating the state to Quitting.
func quitSimulation(c distributorChannels, world [][]byte, w, h, turn int, mu *sync.Mutex) {
	mu.Lock()
	aliveList := getAliveCells(world, w, h)
	mu.Unlock()
	c.events <- FinalTurnComplete{CompletedTurns: turn, Alive: aliveList}
	savePGM(c, world, w, h, turn, mu)
	c.events <- StateChange{CompletedTurns: turn, NewState: Quitting}
}

func readWorldFromIO(c distributorChannels, w, h int) [][]byte {
	world := makeWorld(h, w)

	c.ioCommand <- ioInput
	c.ioFilename <- fmt.Sprintf("%vx%v", w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			world[y][x] = <-c.ioInput
		}
	}

	return world
}

func distributor(p Params, c distributorChannels) {
	h, w := p.ImageHeight, p.ImageWidth

	// init worlds
	world := readWorldFromIO(c, w, h)
	nextWorld := makeWorld(h, w)

	// synchronization primitives
	var mu sync.Mutex // protects snapshots/reads of world in save/count
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	turn := 0
	paused := false

	// initial state
	initialCells := getAliveCells(world, w, h)
	c.events <- CellsFlipped{CompletedTurns: turn, Cells: initialCells}
	c.events <- StateChange{CompletedTurns: turn, NewState: Executing}

	// ticker goroutine
	doneTicker := make(chan struct{})
	var tickerWG sync.WaitGroup
	tickerWG.Add(1)
	go func() {
		defer tickerWG.Done()
		for {
			select {
			case <-ticker.C:
				mu.Lock()
				c.events <- AliveCellsCount{CompletedTurns: turn, CellsCount: countAlive(world)}
				mu.Unlock()
			case <-doneTicker:
				return
			}
		}
	}()

	// unified cleanup
	defer func() {
		close(doneTicker)
		tickerWG.Wait() // ensure ticker goroutine fully stops
		c.ioCommand <- ioCheckIdle
		<-c.ioIdle
		close(c.events)
	}()

mainLoop:
	for {
		select {
		case key := <-c.keyPresses:
			switch key {
			case 's':
				savePGM(c, world, w, h, turn, &mu)
			case 'p':
				paused = !paused
				if paused {
					c.events <- StateChange{CompletedTurns: turn, NewState: Paused}
				} else {
					c.events <- StateChange{CompletedTurns: turn, NewState: Executing}
				}
			case 'q':
				quitSimulation(c, world, w, h, turn, &mu)
				return
			}

		default:
			if paused {
				continue mainLoop
			}

			// reached max turns
			if turn >= p.Turns {
				quitSimulation(c, world, w, h, turn, &mu)
				return
			}

			// advance one turn
			advanceOneTurn(p, world, nextWorld, c, turn+1)

			mu.Lock()
			world, nextWorld = nextWorld, world
			turn++
			currentTurn := turn
			mu.Unlock()

			c.events <- TurnComplete{CompletedTurns: currentTurn}
		}
	}
}
