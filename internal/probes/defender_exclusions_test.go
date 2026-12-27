package probes

import "testing"

func TestRiskyExclusions(t *testing.T) {
	for _, tc := range []struct {
		field string
		risky []string
		fine  []string
	}{
		{"Paths", []string{
			`C:\`, `D:`, `*`, `C:\*`, `D:\*\datos`, `C:/`, `%SystemDrive%\`,
			`C:\Windows`, `C:\Windows\`, `C:\Windows\*`, `%windir%`, `%SystemRoot%\System32`, `C:\Windows\System32\*.exe`, `C:\Win*`,
			`C:\Windows\Prefetch`, `C:\Windows\System32\spool`, `C:\Program Files`, `%ProgramFiles(x86)%`, `C:\Program Files*`,
			`C:\Program Files\*`, `C:\Program Files\Java`, `C:\ProgramData`, `C:\ProgramData\*`, `%ProgramData%`,
			`C:\Users`, `C:\Users\*`, `C:\Users\ana`, `C:\Users\ana\*`, `C:\Users\Public\Documents`, `%PUBLIC%`,
			`C:\Users\ana\AppData`, `C:\Users\*\AppData\Local\*`, `D:\Perfiles\ana\AppData\Roaming`, `%LOCALAPPDATA%`,
			`C:\Users\*\AppData\Local\Temp\*.log`, `%TEMP%`, `%USERPROFILE%`, `%USERPROFILE%\Downloads\juegos`, `C:\Temp\instalador`,
			`\\servidor\share`, `\\servidor\share\*`, `C:\Users\*\:{ScanTrigger:OnAccess}`,
		}, []string{
			`C:\Program Files\Contoso`, `C:\Program Files\Contoso\*`, `%ProgramFiles%\Contoso*\v?\bin\contoso.exe`, `C:\ProgramData\Contoso`,
			`C:\Datos\sql`, `D:\MSSQL\*.mdf`, `C:\Windows\NTDS`, `C:\Windows\SoftwareDistribution\Datastore`, `C:\Windows\System32\spool\PRINTERS`,
			`C:\Windows\Security\database\*.log`, `C:\Users\ana\source\repos`, `C:\Users\ana\AppData\Local\Contoso`,
			`C:\Users\*\AppData\Local\Contoso\*.db`, `\\servidor\share\copias`, `C:\[datos]\web`,
		}},
		{"Extensions", []string{`exe`, `.exe`, `*.exe`, `*`, `*.*`, `.com`, `.sys`, `.jar`, `.vbe`, `.wsf`, `.ps?`, `.PS1`, `lnk`},
			[]string{`mdf`, `.ldf`, `*.vhdx`, `.log`, `.docx`}},
		{"Processes", []string{
			`*`, `powershell.exe`, `POWERSHELL.EXE`, `powershell*`, `C:\Windows\System32\cmd.exe`, `C:\Windows\System32\*`, `%windir%\System32\*.exe`,
			`python.exe`, `C:\Users\ana\Downloads\*`, `C:\Windows\System32\WindowsPowerShell\v1.0\*`,
		}, []string{`sqlservr.exe`, `C:\Program Files\Contoso\contoso.exe`, `C:\Program Files\Contoso\*`, `C:\Contoso\*.exe`}},
	} {
		check := func(x string, want bool) {
			got := riskyExclusions(map[string]any{tc.field: []any{x, ""}})
			if (got["Risky"] != "") != want || got["Total"] != 1.0 {
				t.Errorf("%s %s: %v, peligrosa = %v", tc.field, x, got, want)
			}
		}
		for _, x := range tc.risky {
			check(x, true)
		}
		for _, x := range tc.fine {
			check(x, false)
		}
	}
	got := riskyExclusions(map[string]any{"Paths": []any{`C:\Users\*`, `D:\sql`}, "Extensions": []any{".exe"}, "Processes": []any{"cmd.exe"}})
	if got["Risky"] != `ruta C:\Users\*; extensión .exe; proceso cmd.exe` || got["Total"] != 4.0 {
		t.Errorf("resumen: %v", got)
	}
	if got := riskyExclusions(map[string]any{}); got["Risky"] != "" || got["Total"] != 0.0 {
		t.Errorf("sin exclusiones: %v", got)
	}
}
