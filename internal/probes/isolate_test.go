package probes

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"testing"
	"time"
)

// Ctrl+C llega a todos los programas de la terminal. Una orden lanzada con
// Isolate sigue; una lanzada sin más, muere. Se prueba de verdad, en una
// consola aparte para que la señal no salga de aquí.
func TestIsolate(t *testing.T) {
	const role = "ADARVE_TEST_ISOLATE"
	again := func(as string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestIsolate$")
		cmd.Env = append(os.Environ(), role+"="+as)
		return cmd
	}
	switch os.Getenv(role) {
	case "orden":
		fmt.Println("lista")
		time.Sleep(time.Second)
		os.Exit(7)
	case "adarve":
		signal.Notify(make(chan os.Signal, 2), os.Interrupt)
		if err := enableCtrlC(); err != nil {
			fmt.Println("error:", err)
			os.Exit(1)
		}
		launch := func(isolated bool) int {
			cmd := again("orden")
			if isolated {
				Isolate(cmd)
			}
			out, err := cmd.StdoutPipe()
			if err == nil {
				err = cmd.Start()
			}
			if err == nil {
				_, err = bufio.NewReader(out).ReadString('\n')
			}
			if err == nil {
				err = ctrlC()
			}
			if err != nil {
				fmt.Println("error:", err)
				os.Exit(1)
			}
			_ = cmd.Wait()
			return cmd.ProcessState.ExitCode()
		}
		fmt.Printf("aislada %d, sin aislar %d\n", launch(true), launch(false))
		os.Exit(0)
	}
	cmd := again("adarve")
	Isolate(cmd)
	out, err := cmd.CombinedOutput()
	got := strings.TrimSpace(string(out))
	if err != nil || !strings.HasPrefix(got, "aislada 7,") || strings.HasSuffix(got, "sin aislar 7") {
		t.Errorf("%q %v", got, err)
	}
}
