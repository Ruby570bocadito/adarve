//go:build windows

package schedule

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ruby570bocadito/adarve/internal/probes"
)

// New devuelve el planificador del sistema.
func New() (Scheduler, error) { return taskScheduler{}, nil }

// NewDeadman devuelve cómo armar el dead-man switch en este sistema.
func NewDeadman() (Deadman, error) { return taskScheduler{}, nil }

// taskScheduler usa el Programador de tareas de Windows. La ruta del
// ejecutable y la hora llegan a PowerShell por variables de entorno, nunca
// dentro del script.
type taskScheduler struct{}

const (
	taskPath = `\Adarve\`
	taskName = "Escaneo diario"
)

const psTask = `[Console]::OutputEncoding=[Text.Encoding]::UTF8; $tp='\Adarve\'; $tn='Escaneo diario'; `

// psLegacy retira la tarea de Bastion, el nombre anterior de Adarve, que
// ejecutaría un binario antiguo (o ya desinstalado).
const psLegacy = `$o = Get-ScheduledTask -TaskPath '\Bastion\' -TaskName $tn -ErrorAction SilentlyContinue; ` +
	`if ($o) { Unregister-ScheduledTask -TaskPath '\Bastion\' -TaskName $tn -Confirm:$false }; `

func runPS(ctx context.Context, script string, env ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	exe := probes.System32(`WindowsPowerShell\v1.0\powershell.exe`)
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+psTask+script)
	probes.Isolate(cmd)
	cmd.Env = probes.PSEnviron(env...)
	b, err := cmd.CombinedOutput()
	out := string(b)
	if !utf8.Valid(b) {
		out = probes.DecodeConsole(b)
	}
	if err != nil {
		return out, fmt.Errorf("%s: %v: %s", filepath.Base(exe), err, strings.TrimSpace(out))
	}
	return out, nil
}

func (taskScheduler) Enable(ctx context.Context, exe, at string) (Status, error) {
	_, err := runPS(ctx, psLegacy+`$a = New-ScheduledTaskAction -Execute $env:ADARVE_EXE -Argument 'schedule run'; `+
		// Hora local sin desfase horario: con él, la tarea se desplaza una
		// hora tras cada cambio de horario de verano.
		`$t = New-ScheduledTaskTrigger -Daily -At $env:ADARVE_AT; $t.StartBoundary = (Get-Date $env:ADARVE_AT).ToString('s'); `+
		// También con batería: los portátiles son los que más se mueven
		// de red.
		`$s = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Hours 1); `+
		// SYSTEM por su SID y, si este Windows no lo admite ahí, por su
		// nombre (que no se traduce).
		`$reg = { param($u) Register-ScheduledTask -TaskPath $tp -TaskName $tn -Action $a -Trigger $t -Settings $s `+
		`-Principal (New-ScheduledTaskPrincipal -UserId $u -LogonType ServiceAccount -RunLevel Highest) `+
		`-Description 'Adarve: escaneo y superficie de ataque diarios (adarve schedule).' -Force | Out-Null }; `+
		`try { & $reg 'S-1-5-18' } catch { & $reg 'SYSTEM' }`,
		"ADARVE_EXE="+exe, "ADARVE_AT="+at)
	if err != nil {
		return Status{}, err
	}
	return taskScheduler{}.Get(ctx)
}

func (taskScheduler) Disable(ctx context.Context) error {
	_, err := runPS(ctx, psLegacy+`$t = Get-ScheduledTask -TaskPath $tp -TaskName $tn -ErrorAction SilentlyContinue; `+
		`if ($t) { Unregister-ScheduledTask -TaskPath $tp -TaskName $tn -Confirm:$false }`)
	return err
}

// psDeadman da el nombre de la tarea del dead-man switch de un cambio.
const psDeadman = `$n = 'Dead-man ' + $env:ADARVE_ID; `

// ArmDeadman registra la tarea \Adarve\Dead-man <id> como SYSTEM, con
// arranque en cada inicio del equipo, y la lanza ya: se ejecuta en la
// sesión 0, así que sobrevive a la desconexión o al cierre de la sesión
// RDP, y también a un reinicio antes del plazo.
func (taskScheduler) ArmDeadman(ctx context.Context, exe, id string) error {
	if err := checkDeadmanID(id); err != nil {
		return err
	}
	_, err := runPS(ctx, psDeadman+`$a = New-ScheduledTaskAction -Execute $env:ADARVE_EXE -Argument ('deadman ' + $env:ADARVE_ID); `+
		`$t = New-ScheduledTaskTrigger -AtStartup; `+
		// Con batería también, y sin cortarla mientras espera al plazo.
		`$s = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Days 1); `+
		`$reg = { param($u) Register-ScheduledTask -TaskPath $tp -TaskName $n -Action $a -Trigger $t -Settings $s `+
		`-Principal (New-ScheduledTaskPrincipal -UserId $u -LogonType ServiceAccount -RunLevel Highest) `+
		`-Description 'Adarve: dead-man switch del acceso remoto (adarve harden --include-remote). Se quita al confirmar o al deshacer el cambio.' -Force | Out-Null }; `+
		`try { & $reg 'S-1-5-18' } catch { & $reg 'SYSTEM' }; `+
		`Start-ScheduledTask -TaskPath $tp -TaskName $n`,
		"ADARVE_EXE="+exe, "ADARVE_ID="+id)
	return err
}

func (taskScheduler) DisarmDeadman(ctx context.Context, id string, stop bool) error {
	if err := checkDeadmanID(id); err != nil {
		return err
	}
	stopTask := "0"
	if stop {
		stopTask = "1"
	}
	_, err := runPS(ctx, psDeadman+`$t = Get-ScheduledTask -TaskPath $tp -TaskName $n -ErrorAction SilentlyContinue; `+
		`if ($t) { if ($env:ADARVE_STOP -eq '1') { Stop-ScheduledTask -TaskPath $tp -TaskName $n }; `+
		`Unregister-ScheduledTask -TaskPath $tp -TaskName $n -Confirm:$false }`,
		"ADARVE_ID="+id, "ADARVE_STOP="+stopTask)
	return err
}

// psMissing explica por qué Get-ScheduledTask no encuentra la tarea $tn de la
// carpeta $tp. Para él es lo mismo que no exista que no poder verla (sin
// privilegios), así que se pregunta al servicio, que sí las distingue.
const psMissing = `try { $s = New-Object -ComObject Schedule.Service; $s.Connect(); $null = $s.GetFolder($tp.TrimEnd('\')).GetTask($tn); $h = 0 } ` +
	`catch { $e = $_.Exception; while ($e.InnerException) { $e = $e.InnerException }; $h = $e.HResult }; ` +
	`@{hresult='{0:X8}' -f $h} | ConvertTo-Json -Compress`

// psDescribe describe la tarea $t y su última ejecución $i. Las fechas van en
// el formato 's': en los demás, los dos puntos y hasta el año dependen del
// idioma del equipo (07.45 en Finlandia, 1448 en Arabia Saudí).
const psDescribe = `$s = { param($d) if ($d -and $d.Year -gt 2000) { $d.ToString('s') } else { '' } }; ` +
	`$at = ''; if ($t.Triggers.Count -gt 0 -and $t.Triggers[0].StartBoundary) { $at = & $s ([datetime]$t.Triggers[0].StartBoundary) }; ` +
	`@{state=[string]$t.State; at=$at; exe=[string]$t.Actions[0].Execute; args=[string]$t.Actions[0].Arguments; ` +
	`next=(& $s $i.NextRunTime); last=(& $s $i.LastRunTime); result=[int64]$i.LastTaskResult} | ConvertTo-Json -Compress`

func (taskScheduler) Get(ctx context.Context) (Status, error) {
	out, err := runPS(ctx, `$t = Get-ScheduledTask -TaskPath $tp -TaskName $tn -ErrorAction SilentlyContinue; `+
		`if (-not $t) { `+psMissing+`; return }; $i = $t | Get-ScheduledTaskInfo; `+psDescribe)
	if err != nil {
		return Status{}, err
	}
	return parseTask(out)
}

// parseTask lee lo que escriben psMissing y psDescribe.
func parseTask(out string) (Status, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var v struct {
		HResult, State, At, Exe, Args, Next, Last string
		Result                                    int64
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(lines[len(lines)-1])), &v); err != nil {
		return Status{}, fmt.Errorf("respuesta inesperada del Programador de tareas: %s", strings.TrimSpace(out))
	}
	switch v.HResult {
	case "":
	case "80070002", "80070003": // ni la tarea ni, quizá, su carpeta
		return Status{}, nil
	case "80070005", "00000000":
		return Status{}, ErrHidden
	default:
		return Status{}, fmt.Errorf("el Programador de tareas responde con el error 0x%s", v.HResult)
	}
	show := func(s, layout string) string {
		if d, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
			return d.Format(layout)
		}
		return s
	}
	st := Status{Enabled: !strings.EqualFold(v.State, "Disabled"), Mechanism: `Programador de tareas (` + taskPath + taskName + `)`,
		At: show(v.At, "15:04"), Command: `"` + v.Exe + `" ` + v.Args, NextRun: show(v.Next, "2006-01-02 15:04")}
	if v.Last != "" {
		// Los fallos de la tarea son HRESULT (0x80070002: no encuentra el
		// ejecutable); los códigos de Adarve (0, 1, 3) se ven en decimal.
		code := fmt.Sprintf("%d", v.Result)
		if v.Result > 255 {
			code = fmt.Sprintf("0x%08X", uint32(v.Result)) // #nosec G115 -- HRESULT de 32 bits
		}
		st.Detail = fmt.Sprintf("última ejecución %s, código %s", show(v.Last, "2006-01-02 15:04"), code)
	}
	return st, nil
}
