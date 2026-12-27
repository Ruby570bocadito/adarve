//go:build windows

package selfupdate

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// installPs1 ejecuta code en Windows PowerShell con las funciones y las claves
// de install.ps1, sin ejecutar el instalador.
func installPs1(t *testing.T, code string, env ...string) string {
	t.Helper()
	const load = `$ErrorActionPreference = 'Stop'; [Console]::OutputEncoding = [Text.Encoding]::UTF8
$ast = [Management.Automation.Language.Parser]::ParseFile($env:INSTALL_PS1, [ref]$null, [ref]$null)
foreach ($f in $ast.FindAll({ param($n) $n -is [Management.Automation.Language.FunctionDefinitionAst] }, $false)) { . ([scriptblock]::Create($f.Extent.Text)) }
$Insecure = $false; $Force = $false
`
	script, err := filepath.Abs("../../scripts/install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "prueba.ps1")
	writeFile(t, file, []byte("\ufeff"+load+code))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	cmd.Env = append(append(os.Environ(), "INSTALL_PS1="+script), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func TestInstallPs1Signature(t *testing.T) {
	oldKey, key := newKey(t), newKey(t)
	dir := t.TempDir()
	sums := []byte("abc  adarve_windows_amd64.zip\r\n")
	writeFile(t, filepath.Join(dir, "sums"), sums)
	writeFile(t, filepath.Join(dir, "antigua"), signSums(t, oldKey, sums))
	writeFile(t, filepath.Join(dir, "nueva"), signSums(t, key, sums))
	writeFile(t, filepath.Join(dir, "ajena"), signSums(t, newKey(t), sums))
	writeFile(t, filepath.Join(dir, "rota"), []byte("no es una firma"))
	out := installPs1(t, `$ReleaseKeys = @($env:ANTIGUA, $env:NUEVA)
foreach ($f in 'antigua', 'nueva', 'ajena', 'rota') {
    try { Test-Signature -Sums ([IO.File]::ReadAllBytes("$env:DIR\sums")) -Sig ([IO.File]::ReadAllBytes("$env:DIR\$f")); Write-Output "${f}: vale" }
    catch { Write-Output "${f}: $($_.Exception.Message)" }
}`, "DIR="+dir, "ANTIGUA="+point(t, &oldKey.PublicKey), "NUEVA="+point(t, &key.PublicKey))
	for _, want := range []string{"antigua: vale\n", "nueva: vale\n", "ajena: La firma de checksums.txt no es válida", "rota: La firma de checksums.txt no es válida"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	// Windows Server 2016 trae .NET 4.6, sin estas clases.
	if strings.Contains(readScript(t, "install.ps1"), "Cryptography.ECParameters") {
		t.Error("ECParameters necesita .NET 4.7")
	}
}

// Solo se instala la release pedida y si funciona. El adarve.exe apartado la
// vez anterior puede seguir en uso, y uno corrupto se puede sustituir.
func TestInstallPs1Binary(t *testing.T) {
	newBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "con espacios")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "adarve.exe"), []byte("corrupto"))
	writeFile(t, filepath.Join(dir, "adarve.exe.old"), []byte("en uso"))
	out := installPs1(t, `$exe = "$env:DIR\adarve.exe"
function Intentar([string]$What, [string]$New, [string]$Version) {
    try { Write-Output "${What}: instalada $(Install-Binary -New $New -Exe $exe -Version $Version)" }
    catch { Write-Output "${What}: $($_.Exception.Message)" }
    Write-Output "   $((Get-Item $exe).Length) bytes, $((Get-ChildItem $env:DIR | ForEach-Object Name) -join ' ')"
}
Write-Output "corrupto: [$(Get-ExeVersion $exe)]"
$env:ADARVE_TEST_VERSION = '0.5.0'
Intentar 'otra' $env:NEW 'v9.9.9'
Intentar 'rota' $exe 'v9.9.9'
$open = [IO.File]::Open("$exe.old", 'Open', 'Read', 'Read')
$env:ADARVE_TEST_VERSION = '9.9.9'
Intentar 'la pedida' $env:NEW 'v9.9.9'
$open.Close()
$env:ADARVE_TEST_VERSION = '0.5.0'
Intentar 'cualquiera' $env:NEW 'latest'`, "DIR="+dir, "NEW="+newBin)
	fi, err := os.Stat(newBin)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"corrupto: []\n",
		"otra: Se pidió la v9.9.9, pero el archivo es de otra versión (v0.5.0): no se instala\n   8 bytes, adarve.exe adarve.exe.old\n",
		"rota: El adarve.exe descargado no funciona en este equipo: no se instala\n   8 bytes, adarve.exe adarve.exe.old\n",
		"la pedida: instalada v9.9.9\n   " + strconv.FormatInt(fi.Size(), 10) + " bytes, adarve.exe adarve.exe.old\n",
		"cualquiera: instalada v0.5.0\n   " + strconv.FormatInt(fi.Size(), 10) + " bytes, adarve.exe\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
}

// Deploy-Adarve.ps1 (GPO, Intune) sustituye un adarve.exe corrupto en vez de
// pararse en él cada vez que arranca el equipo.
func TestDeployPs1CorruptBinary(t *testing.T) {
	deploy, err := filepath.Abs("../../deploy/windows/Deploy-Adarve.ps1")
	if err != nil {
		t.Fatal(err)
	}
	newBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "adarve.exe"), []byte("corrupto"))
	// Dentro de un try, como en el script: es lo que convierte el error en el final.
	out := installPs1(t, `try { Write-Output "[$(Get-InstalledVersion "$env:DIR\adarve.exe")] [$(Get-InstalledVersion "$env:DIR\no-existe.exe")] [$(Get-InstalledVersion $env:NEW)]" }
catch { Write-Output "SE PARA: $($_.Exception.Message)" }`,
		"INSTALL_PS1="+deploy, "DIR="+dir, "NEW="+newBin, "ADARVE_TEST_VERSION=9.9.9")
	if out != "[] [] [v9.9.9]\n" {
		t.Errorf("versiones: %s", out)
	}
}

// Las demás entradas del PATH del sistema se quedan como estaban, con sus
// variables sin expandir. La clave del registro es de mentira.
func TestInstallPs1Path(t *testing.T) {
	out := installPs1(t, `function Clave([string]$Value, [string]$Kind) {
    $k = New-Object PSObject -Property @{ Value = $Value; Kind = $Kind; Writes = 0 }
    $k | Add-Member ScriptMethod GetValue { param($n, $d, $o) if ("$o" -eq 'DoNotExpandEnvironmentNames') { $this.Value } else { [Environment]::ExpandEnvironmentVariables($this.Value) } }
    $k | Add-Member ScriptMethod GetValueKind { param($n) $this.Kind }
    $k | Add-Member ScriptMethod SetValue { param($n, $v, $k) $this.Value = $v; $this.Kind = "$k"; $this.Writes++ }
    return $k
}
function Ver($Key, [bool]$Changed) { Write-Output "$Changed $($Key.Writes) $($Key.Kind) $($Key.Value)" }
$dir = Join-Path $env:SystemRoot 'Adarve'
$k = Clave '%SystemRoot%\system32;C:\Bastion\;%SystemRoot%' 'ExpandString'
Ver $k (Edit-PathValue -Key $k -Add $dir)
Ver $k (Edit-PathValue -Key $k -Add $dir)
Ver $k (Edit-PathValue -Key $k -Remove 'C:\Bastion')
Ver $k (Edit-PathValue -Key $k -Remove 'C:\Bastion')
$k = Clave 'C:\Windows;%SystemRoot%\Adarve\;' 'String'
Ver $k (Edit-PathValue -Key $k -Add $dir)
Ver $k (Edit-PathValue -Key $k -Remove $dir)`)
	want := strings.ReplaceAll(`True 1 ExpandString %SystemRoot%\system32;C:\Bastion\;%SystemRoot%;$R\Adarve
False 1 ExpandString %SystemRoot%\system32;C:\Bastion\;%SystemRoot%;$R\Adarve
True 2 ExpandString %SystemRoot%\system32;%SystemRoot%;$R\Adarve
False 2 ExpandString %SystemRoot%\system32;%SystemRoot%;$R\Adarve
False 0 String C:\Windows;%SystemRoot%\Adarve\;
True 1 String C:\Windows
`, "$R", os.Getenv("SystemRoot"))
	if out != want {
		t.Errorf("resultado:\n%squería:\n%s", out, want)
	}
}

// La ventana de administrador ejecuta el instalador de este repositorio aunque
// un programa del usuario haya fijado ADARVE_REPO, y puede ejecutar un script.
func TestInstallPs1Elevation(t *testing.T) {
	out := installPs1(t, `function Test-Admin { return $false }
function Start-Process { param($FilePath, $Verb, $ArgumentList) Write-Output ($ArgumentList -join ' ') }
function Get-AdarveArch { throw 'la prueba no debe pasar de aqui' }
$Version = 'latest'; $ReleasesUrl = ''
Install-Adarve
$Repo = 'otro/adarve'
Install-Adarve`, "ADARVE_REPO=intruso/adarve")
	var cmds []string
	for _, line := range strings.Split(out, "\n") {
		args, enc, ok := strings.Cut(line, " -EncodedCommand ")
		if !ok {
			continue
		}
		if !strings.Contains(args, "-ExecutionPolicy Bypass") {
			t.Errorf("la ventana elevada no podrá ejecutar un install.ps1 descargado: %s", args)
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc))
		if err != nil {
			t.Fatal(err)
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		cmds = append(cmds, string(utf16.Decode(u)))
	}
	if len(cmds) != 2 {
		t.Fatalf("órdenes: %q\n%s", cmds, out)
	}
	if !strings.Contains(cmds[0], "/Ruby570bocadito/adarve/main/scripts/install.ps1'") || !strings.Contains(cmds[0], "-Repo 'intruso/adarve'") {
		t.Errorf("con ADARVE_REPO: %s", cmds[0])
	}
	if !strings.Contains(cmds[1], "/otro/adarve/main/scripts/install.ps1'") {
		t.Errorf("con -Repo: %s", cmds[1])
	}
}

// La ronda de Bastion se pasa a la misma hora en cualquier idioma, y solo si
// estaba activada.
func TestInstallPs1TaskTime(t *testing.T) {
	out := installPs1(t, `$tr = [pscustomobject]@{ StartBoundary = '2026-12-23T07:45:00' }
foreach ($c in 'es-ES', 'fi-FI') {
    [Threading.Thread]::CurrentThread.CurrentCulture = $c
    Write-Output "[$(Get-TaskTime ([pscustomobject]@{ State = 'Ready'; Triggers = @($tr) }))]"
}
Write-Output "[$(Get-TaskTime ([pscustomobject]@{ State = 'Disabled'; Triggers = @($tr) }))]"
Write-Output "[$(Get-TaskTime ([pscustomobject]@{ State = 'Ready'; Triggers = @() }))]"`)
	if out != "[07:45]\n[07:45]\n[]\n[09:00]\n" {
		t.Errorf("horas:\n%s", out)
	}
}

// Desinstalar con un cambio del acceso remoto sin confirmar quitaría lo único
// que lo deshace. Todo lo que cambia el equipo está sustituido.
func TestInstallPs1UninstallPending(t *testing.T) {
	out := installPs1(t, `function Get-ScheduledTask { param($TaskPath, $TaskName, $ErrorAction) if (-not $TaskName) { [pscustomobject]@{ TaskPath = $TaskPath; TaskName = 'Dead-man chg-20261223-101010' } } }
function Stop-ScheduledTask { param($TaskPath, $TaskName, $ErrorAction) Write-Output "detener $TaskName" }
function Unregister-ScheduledTask { param([switch]$Confirm) process { Write-Output "quitar $($_.TaskName)" } }
function Remove-Item { Write-Output "borrar $args" }
function Edit-MachinePath { return $true }
try { Uninstall-Adarve -InstallDir "$env:TEMP\no-existe-adarve" -DataDir "$env:TEMP\no-existe-adarve" } catch { Write-Output "ERROR $($_.Exception.Message)" }
Write-Output '---'
$Force = $true
Uninstall-Adarve -InstallDir "$env:TEMP\no-existe-adarve" -DataDir "$env:TEMP\no-existe-adarve"`)
	refused, forced, _ := strings.Cut(out, "---")
	if !strings.HasPrefix(refused, "ERROR Hay un cambio del acceso remoto sin confirmar") || strings.Contains(refused, "quitar") {
		t.Errorf("sin -Force:\n%s", refused)
	}
	if !strings.Contains(forced, "quitar Dead-man chg-20261223-101010") {
		t.Errorf("con -Force:\n%s", forced)
	}
}
