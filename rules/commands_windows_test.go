package rules_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
	"github.com/Ruby570bocadito/adarve/rules"
)

// paste pega en PowerShell los comandos de una regla, con funciones en lugar
// de los cmdlets y sin poder cargar los de verdad. Devuelve lo que escriben y
// lo que las funciones han apuntado en $log.
func paste(t *testing.T, id, stubs string) string {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(probes.System32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command",
		"$PSModuleAutoLoadingPreference='None'; Import-Module Microsoft.PowerShell.Utility; $env:Path=''; $global:log=@()\n"+
			stubs+"\n"+c.Rule(id).Remediation.Commands+"\n'log: ' + ($global:log -join ', ')").CombinedOutput()
	if err != nil {
		t.Errorf("%s: %v\n%s", id, err, out)
	}
	return string(out)
}

// En Windows Server no existe MicrosoftWindowsPowerShellV2Root: los comandos
// tienen que quitar PowerShell 2.0 también ahí.
func TestPowerShellV2Commands(t *testing.T) {
	for stubs, want := range map[string]string{
		`function Disable-WindowsOptionalFeature { param([switch]$Online, $FeatureName, [switch]$NoRestart) $global:log += $FeatureName }`: "MicrosoftWindowsPowerShellV2Root",
		`function Disable-WindowsOptionalFeature { param([switch]$Online, $FeatureName, [switch]$NoRestart) Write-Error 'no existe' }
function Uninstall-WindowsFeature { param($Name) $global:log += $Name }`: "PowerShell-V2",
	} {
		if out := paste(t, "WIN-PS-002", stubs); !strings.Contains(out, "log: "+want+"\r\n") {
			t.Errorf("%s\nquería %s", out, want)
		}
	}
}

// Los comandos de BitLocker tienen que dejar siempre una contraseña de
// recuperación y servir tanto para una unidad sin cifrar como para la que
// Windows 11 cifra solo y deja sin protección (Enable-BitLocker no hace nada
// en ella).
func TestBitLockerCommands(t *testing.T) {
	const stubs = `$global:keys=@();
function Get-BitLockerVolume { param($MountPoint) [pscustomobject]@{VolumeStatus=$status; KeyProtector=$global:keys} }
function Add-BitLockerKeyProtector { param($MountPoint, [switch]$RecoveryPasswordProtector, [switch]$TpmProtector)
  $type = if ($RecoveryPasswordProtector) { 'RecoveryPassword' } elseif ($TpmProtector) { 'Tpm' }
  $global:log += 'protector ' + $type; $global:keys += [pscustomobject]@{KeyProtectorType=$type; KeyProtectorId='{1}'; RecoveryPassword='clave-' + $type} }
function Enable-BitLocker { param($MountPoint, [switch]$TpmProtector, $EncryptionMethod) $global:log += 'cifrar con ' + $EncryptionMethod + ' y TPM ' + $TpmProtector }
function Resume-BitLocker { param($MountPoint) $global:log += 'reanudar' }
`
	for status, want := range map[string]string{
		"FullyDecrypted": "protector RecoveryPassword, cifrar con XtsAes256 y TPM True",
		"FullyEncrypted": "protector RecoveryPassword, protector Tpm, reanudar",
	} {
		out := paste(t, "WIN-ENC-001", "$status='"+status+"'; "+stubs)
		if !strings.Contains(out, "log: "+want+"\r\n") || !strings.Contains(out, "clave-RecoveryPassword") {
			t.Errorf("%s: %s\nquería %s", status, out, want)
		}
	}
}
