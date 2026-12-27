package probes

// Clasificación de las exclusiones de Microsoft Defender (WIN-DEF-013),
// separada de la consulta para poder probarla en cualquier plataforma.

import (
	"path"
	"slices"
	"strings"
)

// Lo que Microsoft pide no excluir nunca, más los intérpretes que el malware
// usa para ejecutarse:
// https://learn.microsoft.com/en-us/defender-endpoint/defender-endpoint-exclusions-common-mistakes
var (
	// malwareFolders son sitios donde se deja un programa malicioso. Una
	// exclusión es peligrosa si Defender dejaría de mirar un ejecutable
	// guardado en alguno, la escriba como la escriba: C:\Users, C:\Users\*
	// y %SystemDrive%\ abren la misma puerta. "*" es cualquier usuario;
	// "cualquiera" es una carpeta que nadie nombra: solo la cubre quien
	// excluye la de arriba entera, no quien excluye la de su programa.
	malwareFolders = []string{
		`windows`, `windows\system32`, `windows\syswow64`, `windows\system32\windowspowershell\v1.0`,
		`windows\temp`, `windows\prefetch`, `windows\system32\spool`, `windows\system32\catroot2`,
		`program files\cualquiera`, `program files (x86)\cualquiera`, `program files\java`, `program files (x86)\java`,
		`programdata\cualquiera`, `users\*`, `users\*\appdata\roaming`, `users\*\appdata\local`, `users\*\appdata\locallow`,
	}
	codeExtensions = []string{
		"exe", "dll", "sys", "com", "scr", "cpl", "ocx", "msi", "ps1", "psm1", "bat", "cmd", "vbs", "vbe", "js", "jse",
		"wsf", "wsh", "hta", "jar", "py", "reg", "inf", "lnk", "url", "job",
	}
	abusedPrograms = []string{
		"powershell.exe", "pwsh.exe", "cmd.exe", "wscript.exe", "cscript.exe", "mshta.exe", "rundll32.exe", "regsvr32.exe",
		"msiexec.exe", "certutil.exe", "bitsadmin.exe", "schtasks.exe", "svchost.exe", "wmic.exe", "wuauclt.exe", "psexec.exe",
		"bash.exe", "python.exe", "pythonw.exe", "java.exe", "dotnet.exe", "msbuild.exe", "csi.exe", "rcsi.exe", "dnx.exe",
		"fsi.exe", "fsianycpu.exe", "addinprocess.exe", "addinprocess32.exe", "addinutil.exe", "bginfo.exe", "cdb.exe",
		"dbghost.exe", "dbgsvc.exe", "kd.exe", "ntkd.exe", "ntsd.exe", "windbg.exe", "acrord32.exe", "excel.exe",
		"iexplore.exe", "outlook.exe", "powerpnt.exe", "winword.exe",
	}
	// Defender resuelve las variables como la cuenta SYSTEM, pero quien
	// escribe %APPDATA% quería excluir la suya: se mira como tal.
	exclusionVars = strings.NewReplacer(
		`%systemdrive%`, ``, `%systemroot%`, `\windows`, `%windir%`, `\windows`, `%temp%`, `\windows\temp`, `%tmp%`, `\windows\temp`,
		`%programdata%`, `\programdata`, `%allusersprofile%`, `\programdata`, `%public%`, `\users\public`,
		`%programfiles%`, `\program files`, `%programfiles(x86)%`, `\program files (x86)`,
		`%userprofile%`, `\users\x`, `%appdata%`, `\users\x\appdata\roaming`, `%localappdata%`, `\users\x\appdata\local`,
	)
)

// riskyExclusions resume las exclusiones (Paths, Extensions y Processes) en
// cuántas hay (Total) y cuáles anulan la protección (Risky).
func riskyExclusions(data map[string]any) map[string]any {
	total, risky := 0, []string{}
	for _, k := range []struct {
		field, label string
		bad          func(string) bool
	}{{"Paths", "ruta", riskyPath}, {"Extensions", "extensión", riskyExtension}, {"Processes", "proceso", riskyProcess}} {
		for _, x := range Params(data).Strings(k.field) {
			if x == "" {
				continue
			}
			total++
			if k.bad(strings.ToLower(x)) {
				risky = append(risky, k.label+" "+x)
			}
		}
	}
	return map[string]any{"Total": float64(total), "Risky": strings.Join(risky, "; ")}
}

// exclusionParts parte una ruta excluida en carpetas, sin unidad ni recurso
// de red: excluir D:\ o \\servidor\datos enteros es tan grave como C:\.
func exclusionParts(x string) []string {
	x, _, _ = strings.Cut(x, `\:{`) // exclusión contextual: ruta\:{Process:…}
	x = exclusionVars.Replace(strings.ReplaceAll(x, "/", `\`))
	share := strings.HasPrefix(x, `\\`)
	if len(x) > 1 && x[1] == ':' {
		x = x[2:]
	}
	parts := strings.FieldsFunc(x, func(r rune) bool { return r == '\\' })
	if share {
		parts = parts[min(2, len(parts)):]
	}
	// Los perfiles pueden estar en otro sitio (D:\Perfiles\ana\AppData).
	if i := slices.Index(parts, "appdata"); i >= 0 {
		parts = append([]string{"users", "x"}, parts[i:]...)
	}
	return parts
}

func riskyPath(x string) bool {
	parts := exclusionParts(x)
	if len(parts) == 0 || strings.HasPrefix(parts[0], "*") {
		return true
	}
	for i, p := range parts {
		// Donde escribe cualquiera, tampoco vale excluir una subcarpeta.
		if p == "temp" || p == "tmp" || p == "downloads" || p == "descargas" || (p == "public" && i > 0 && parts[i-1] == "users") {
			return true
		}
	}
	for _, f := range malwareFolders {
		if excludes(parts, strings.Split(f+`\x.exe`, `\`)) {
			return true
		}
	}
	return false
}

// excludes indica si la ruta excluida cubre el fichero: una exclusión de
// carpeta vale para todo lo que cuelga de ella y cada comodín, para una
// carpeta.
func excludes(parts, file []string) bool {
	if len(parts) > len(file) {
		return false
	}
	for i, p := range parts {
		if file[i] != "*" && !wildcard(p, file[i]) {
			return false
		}
	}
	return true
}

func wildcard(pattern, name string) bool {
	ok, _ := path.Match(strings.ReplaceAll(pattern, "[", `\[`), name)
	return ok
}

func anyWildcard(pattern string, names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return wildcard(pattern, n) })
}

func riskyExtension(x string) bool {
	return anyWildcard(strings.TrimPrefix(strings.TrimPrefix(x, "*."), "."), codeExtensions)
}

func riskyProcess(x string) bool {
	parts := exclusionParts(x)
	if len(parts) == 0 {
		return true
	}
	name := parts[len(parts)-1]
	// C:\MiApp\* excluye lo que abra cualquier programa de esa carpeta: es
	// tan peligroso como la carpeta.
	if len(parts) > 1 && wildcard(name, "x.exe") {
		return riskyPath(x)
	}
	return anyWildcard(name, abusedPrograms)
}
