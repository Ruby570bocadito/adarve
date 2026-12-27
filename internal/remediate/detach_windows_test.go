//go:build windows

package remediate

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestHelperSession no es un test: es la terminal de una sesión, que lanza el
// dead-man switch como SpawnDeadman, y el propio dead-man, que solo espera.
func TestHelperSession(t *testing.T) {
	switch os.Getenv("ADARVE_TEST_SESSION") {
	case "":
		t.Skip("solo como proceso auxiliar")
	case "deadman":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n') // hasta que esté en el objeto de trabajo
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSession$")
	cmd.Env = append(os.Environ(), "ADARVE_TEST_SESSION=deadman")
	if err := startDetached(cmd); err != nil {
		fmt.Println(err)
	} else {
		fmt.Println(cmd.Process.Pid)
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

// Una sesión de sshd va en un objeto de trabajo que mata sus procesos al
// cortarse: el dead-man switch tiene que salir de él, o moriría justo cuando
// hace falta. Si la sesión no deja salir, no arranca y se dice.
func TestDetachSurvivesSession(t *testing.T) {
	session := func(limits uint32) (windows.Handle, string) {
		t.Helper()
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | limits
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperSession$")
		cmd.Env = append(os.Environ(), "ADARVE_TEST_SESSION=shell")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h) //nolint:errcheck
		if err := windows.AssignProcessToJobObject(job, h); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(in, "\n")
		line, _ := bufio.NewReader(out).ReadString('\n')
		return job, strings.TrimSpace(line)
	}

	job, line := session(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK) // los límites de sshd
	pid, err := strconv.Atoi(line)
	if err != nil {
		t.Fatalf("el dead-man switch no arranca: %q", line)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	windows.CloseHandle(job)     //nolint:errcheck // se corta la conexión
	if ev, _ := windows.WaitForSingleObject(h, 2000); ev != uint32(windows.WAIT_TIMEOUT) {
		t.Error("el dead-man switch muere con la sesión")
	}
	_ = windows.TerminateProcess(h, 0)

	job, line = session(0)
	defer windows.CloseHandle(job) //nolint:errcheck
	if !strings.Contains(line, "no deja lanzar uno que la sobreviva") {
		t.Errorf("una sesión que no deja salir a sus procesos: %q", line)
	}
}
