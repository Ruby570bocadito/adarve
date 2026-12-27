<#
=============================================================================
 Adarve: instalador para Windows 10/11 y Windows Server 2016-2025

 Instala o actualiza Adarve, lo prepara y lanza un primer escaneo.
 Abre PowerShell como administrador y pega:

   irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1 | iex

 Con opciones:

   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1))) -NoScan
   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1))) -Uninstall

 Opciones:
   -Version <tag>       una release concreta, como v1.0.0 (por defecto, la
                        publicada como latest)
   -NoScan              no lanzar el primer escaneo
   -NoOpen              no abrir el informe HTML al terminar
   -Force               reinstalar aunque ya tengas esa release; con -Uninstall,
                        seguir aunque haya un cambio del acceso remoto sin
                        confirmar
   -Local <archivo>     instalar desde un .zip local, sin red (necesita
                        checksums.txt en la misma carpeta)
   -Insecure            instalar una release sin firma (las anteriores a la
                        v1.0.0) o, con -Local, sin checksums.txt; una firma que no
                        vale se rechaza siempre
   -Repo <owner/nombre> repositorio de GitHub
   -ReleasesUrl <url>   espejo interno de releases (https://...)
   -Uninstall [-Purge]  desinstalar (con -Purge, borrar config e informes)

 Variables equivalentes: ADARVE_VERSION, ADARVE_NO_SCAN=1, ADARVE_REPO,
 ADARVE_RELEASES_URL.

 Seguridad: antes de instalar se comprueban la firma de checksums.txt
 (checksums.txt.sig, con las claves de $ReleaseKeys), la suma SHA-256 del .zip
 y que adarve.exe sea el de la release pedida.

 Este fichero solo lleva ASCII: las tildes de los mensajes las pone Es.
=============================================================================
#>
param(
    [string]$Version = $(if ($env:ADARVE_VERSION) { $env:ADARVE_VERSION } else { 'latest' }),
    [string]$Repo,
    [string]$ReleasesUrl = $env:ADARVE_RELEASES_URL,
    [string]$Local,
    [switch]$NoScan,
    [switch]$NoOpen,
    [switch]$Force,
    [switch]$Uninstall,
    [switch]$Purge,
    [switch]$Insecure
)

# Las claves que pueden firmar checksums.txt: las de
# internal/selfupdate/release-signing.pub (un test lo comprueba), con las
# coordenadas X e Y de cada punto en base64. Hay varias mientras se cambia de
# clave.
$ReleaseKeys = @(
    'NavP7OxSrWmDs7jZimtPx56gl24SmPwVLAnoo+XKfzll9cxpWQ4/KsNPNw6gorkKz5WHpQBKX/qc4A5tWedLTA=='
)

# Es pone las tildes de un texto: 'versio~n', 'an~adir', '?~ya?'. Windows
# PowerShell 5.1 lee un fichero sin BOM con el juego de caracteres del equipo, y
# con BOM falla "irm | iex": escritas tal cual, se ven mal en uno de los dos.
function Es([string]$s) {
    foreach ($c in @('a', 225), @('e', 233), @('i', 237), @('o', 243), @('u', 250), @('n', 241), @('?', 191)) {
        $s = $s.Replace($c[0] + '~', [string][char]$c[1])
    }
    return $s
}

function Install-Adarve {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest va mucho mejor sin la barra

    # Windows PowerShell 5.1 no activa TLS 1.2 por defecto en sistemas antiguos.
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch { }

    # El script que se ejecuta con privilegios es el de este repositorio, o el
    # del que pida -Repo. ADARVE_REPO no lo cambia: esa variable la puede fijar
    # cualquier programa del usuario. Y lo que se descargue de otro repositorio
    # tiene que llevar la firma de $ReleaseKeys.
    $official = 'Ruby570bocadito/adarve'
    $scriptRepo = $official
    if ($Repo) { $scriptRepo = $Repo }
    elseif ($env:ADARVE_REPO) { $Repo = $env:ADARVE_REPO }
    else { $Repo = $official }
    if ($Repo -notmatch '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$') { throw ((Es 'Repositorio no va~lido: {0} (formato owner/nombre)') -f $Repo) }
    $ScriptUrl = "https://raw.githubusercontent.com/$scriptRepo/main/scripts/install.ps1"
    if (-not $ReleasesUrl) { $ReleasesUrl = "https://github.com/$Repo/releases" }
    $ReleasesUrl = $ReleasesUrl.TrimEnd('/')
    # Las sumas viajan por el mismo canal que el binario: sin TLS no
    # protegen de nada. HTTP solo hacia el propio equipo (pruebas).
    if ($ReleasesUrl -notmatch '^https://' -and $ReleasesUrl -notmatch '^http://(127\.0\.0\.1|localhost)(:\d+)?(/|$)') {
        throw ((Es 'La direccio~n de releases debe usar https:// ({0})') -f $ReleasesUrl)
    }
    if ($Version -ne 'latest') { $Version = ConvertTo-AdarveTag $Version }
    # El proceso elevado arranca en otra carpeta: con una ruta relativa no
    # encuentra el archivo.
    if ($Local) { $Local = (Resolve-Path -LiteralPath $Local -ErrorAction Stop).Path }
    $InstallDir = Join-Path (Get-ProgramFiles) 'Adarve'
    $Exe        = Join-Path $InstallDir 'adarve.exe'
    $DataDir    = Join-Path $env:ProgramData 'Adarve'

    Write-Banner

    # --- Privilegios ----------------------------------------------------------
    if (-not (Test-Admin)) {
        Write-Step (Es 'Se necesitan permisos de administrador: se abrira~ una ventana elevada (UAC)')
        # Cada valor va entre comillas simples con las suyas duplicadas, y la
        # orden completa viaja codificada (-EncodedCommand): una ruta o un
        # valor con comillas o espacios no puede romperla ni colar otra orden.
        $flags = @()
        if ($Version -ne 'latest') { $flags += '-Version ' + (ConvertTo-PSLiteral $Version) }
        if ($Local)       { $flags += '-Local ' + (ConvertTo-PSLiteral $Local) }
        if ($ReleasesUrl -ne "https://github.com/$Repo/releases") { $flags += '-ReleasesUrl ' + (ConvertTo-PSLiteral $ReleasesUrl) }
        if ($NoScan)      { $flags += '-NoScan' }
        if ($NoOpen)      { $flags += '-NoOpen' }
        if ($Force)       { $flags += '-Force' }
        if ($Uninstall)   { $flags += '-Uninstall' }
        if ($Purge)       { $flags += '-Purge' }
        if ($Insecure)    { $flags += '-Insecure' }
        $flags += '-Repo ' + (ConvertTo-PSLiteral $Repo)
        if ($PSCommandPath) {
            $cmd = '& ' + (ConvertTo-PSLiteral $PSCommandPath) + ' ' + ($flags -join ' ')
        } else {
            $cmd = '& ([scriptblock]::Create((Invoke-RestMethod ' + (ConvertTo-PSLiteral $ScriptUrl) + '))) ' + ($flags -join ' ')
        }
        $encoded = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($cmd))
        # Bypass solo para esa ventana: quien ha lanzado install.ps1 desde un
        # fichero ya lo ha permitido en esta, y la elevada no hereda el permiso.
        Start-Process -FilePath (Get-PowerShellExe) -Verb RunAs -ArgumentList @('-NoProfile', '-NoExit', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', $encoded)
        return
    }

    if ($Uninstall) { Uninstall-Adarve -InstallDir $InstallDir -DataDir $DataDir; return }

    $arch = Get-AdarveArch
    $asset = "adarve_windows_$arch.zip"
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("adarve-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null

    # adarve.exe escribe UTF-8; sin esto PowerShell lee su salida en el juego de
    # caracteres OEM y las tildes salen corruptas.
    $prevEncoding = [Console]::OutputEncoding
    try { [Console]::OutputEncoding = [Text.Encoding]::UTF8 } catch { }

    try {
        # --- 1. La release pedida y la instalada ------------------------------
        $current = Get-ExeVersion $Exe

        $zip = Join-Path $tmp $asset
        $doInstall = $true
        if ($Local) {
            Write-Step ((Es 'Instalacio~n sin conexio~n desde {0}') -f $Local)
            if (-not (Test-Path $Local)) { throw "No existe $Local" }
            Copy-Item -LiteralPath $Local $zip
            $sums = Join-Path (Split-Path -Parent $Local) 'checksums.txt'
            if (Test-Path -LiteralPath $sums) {
                $sig = $null
                if (Test-Path -LiteralPath "$sums.sig") { $sig = [IO.File]::ReadAllBytes("$sums.sig") }
                Test-Signature -Sums ([IO.File]::ReadAllBytes($sums)) -Sig $sig
                Test-Checksum -File $zip -Asset $asset -Sums (Get-Content -LiteralPath $sums -Raw)
            }
            elseif ($Insecure) { Write-Warn 'No hay checksums.txt junto al archivo: se instala SIN verificar la integridad (-Insecure)' }
            else { throw (Es 'No hay checksums.txt junto al archivo: desca~rgalo de la misma release para verificarlo (o usa -Insecure bajo tu responsabilidad)') }
        } else {
            if ($Version -eq 'latest') {
                Write-Step ((Es 'Buscando la u~ltima versio~n en {0}') -f $ReleasesUrl)
                $Version = ([string](Invoke-RestMethod -UseBasicParsing "$ReleasesUrl/latest/download/version.txt")).Trim()
                if (-not $Version) { throw (Es 'version.txt vaci~o') }
                $Version = ConvertTo-AdarveTag $Version
            }
            if ($current -eq $Version -and -not $Force) {
                Write-Ok ((Es 'Adarve {0} ya esta~ instalado y actualizado') -f $Version)
                $doInstall = $false
            } else {
                if ($current) { Write-Step "Actualizando Adarve $current -> $Version ($arch)" }
                else { Write-Step "Instalando Adarve $Version ($arch)" }
                $base = "$ReleasesUrl/download/$Version"
                # Los bytes exactos: la firma es de ese fichero, no de su texto.
                $sumsFile = Join-Path $tmp 'checksums.txt'
                Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $sumsFile
                $sig = $null
                try {
                    Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt.sig" -OutFile "$sumsFile.sig"
                    $sig = [IO.File]::ReadAllBytes("$sumsFile.sig")
                } catch { }
                Test-Signature -Sums ([IO.File]::ReadAllBytes($sumsFile)) -Sig $sig
                $sums = [IO.File]::ReadAllText($sumsFile)
                Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile $zip
                Test-Checksum -File $zip -Asset $asset -Sums $sums
            }
        }

        if ($doInstall) {
            $extract = Join-Path $tmp 'x'
            Expand-Archive -Path $zip -DestinationPath $extract -Force
            $new = Get-ChildItem -Path $extract -Recurse -Filter 'adarve.exe' | Select-Object -First 1
            if (-not $new) { throw 'El archivo no contiene adarve.exe' }
            New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
            $got = Install-Binary -New $new.FullName -Exe $Exe -Version $Version
            Write-Ok "Instalado en $Exe ($got)"
            Add-ToMachinePath $InstallDir
        }

        # --- 2. Preparar las carpetas -----------------------------------------
        Write-Step 'Preparando Adarve'
        & $Exe init --no-color | ForEach-Object { "  $_" }
        if ($LASTEXITCODE -ne 0) { throw (Es 'adarve init fallo~') }
        Remove-Bastion -Exe $Exe

        # --- 3. Primer escaneo (solo lectura) ---------------------------------
        if (-not $NoScan) {
            Write-Step 'Primer escaneo (solo lectura: no se modifica nada)'
            $scanArgs = @('scan', '--save')
            if (-not $NoOpen -and [Environment]::UserInteractive) { $scanArgs += '--open' }
            & $Exe @scanArgs
        }

        Write-Summary
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
        try { [Console]::OutputEncoding = $prevEncoding } catch { }
    }
}

function Test-Admin {
    return ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function ConvertTo-PSLiteral([string]$s) {
    # Cadena literal de PowerShell: entre comillas simples, no se expande nada.
    return "'" + ($s -replace "'", "''") + "'"
}

function ConvertTo-AdarveTag([string]$v) {
    # vX.Y.Z[-pre] (acepta 0.2.0); nada diferente, porque va en las URLs.
    $t = 'v' + $v.Trim().TrimStart('v')
    if ($t -notmatch '^v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$') { throw ((Es 'Versio~n no va~lida: {0} (ejemplo: v1.0.0)') -f $v) }
    return $t
}

function Get-PowerShellExe {
    $p = (Get-Process -Id $PID).Path
    if ($p) { return $p }
    return (Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe')
}

# Get-ProgramFiles es la carpeta de programas de 64 bits, incluso desde un
# PowerShell de 32 bits (el agente de Intune instala desde uno las aplicaciones
# Win32), donde $env:ProgramFiles es "Program Files (x86)".
function Get-ProgramFiles {
    if ($env:ProgramW6432) { return $env:ProgramW6432 }
    return $env:ProgramFiles
}

function Get-AdarveArch {
    $a = $env:PROCESSOR_ARCHITEW6432
    if (-not $a) { $a = $env:PROCESSOR_ARCHITECTURE }
    switch ($a) {
        'AMD64' { return 'amd64' }
        'ARM64' { return 'arm64' }
        default { throw "Arquitectura no soportada: $a (soportadas: AMD64, ARM64)" }
    }
}

# Get-ExeVersion devuelve la release de un adarve.exe (vX.Y.Z), o $null si no
# existe o no se puede ejecutar. Con 'Stop', Windows PowerShell 5.1 convierte en
# un error lo que el programa escriba en stderr, y un adarve.exe corrupto paraba
# el instalador, que es justo lo que se usa para arreglarlo.
function Get-ExeVersion([string]$File) {
    if (-not (Test-Path -LiteralPath $File)) { return $null }
    $ErrorActionPreference = 'Continue'
    try { $out = @(& $File version --short 2>$null) } catch { return $null }
    if ($LASTEXITCODE -ne 0 -or -not $out) { return $null }
    return 'v' + ([string]$out[0]).Trim().TrimStart('v')
}

# Install-Binary deja $New como $Exe y devuelve su release. Antes comprueba, ya
# en su carpeta, que funciona en este equipo y que es la pedida: la firma prueba
# que es de Adarve, pero un espejo puede servir una antigua con la etiqueta de
# la nueva.
function Install-Binary([string]$New, [string]$Exe, [string]$Version) {
    $dir = Split-Path -Parent $Exe
    $staged = Join-Path $dir 'adarve.new.exe'
    try {
        try { Copy-Item -LiteralPath $New $staged -Force }
        catch { throw "No se pudo copiar adarve.exe en ${dir}: $($_.Exception.Message)" }
        Unblock-File -LiteralPath $staged -ErrorAction SilentlyContinue
        $got = Get-ExeVersion $staged
        if (-not $got) { throw 'El adarve.exe descargado no funciona en este equipo: no se instala' }
        if ($Version -ne 'latest' -and $got -ne $Version) {
            throw ((Es 'Se pidio~ la {0}, pero el archivo es de otra versio~n ({1}): no se instala') -f $Version, $got)
        }
        # Un ejecutable en uso no se puede sobrescribir ni borrar, pero se deja
        # renombrar. El de la vez anterior puede seguir abierto: entonces, otro
        # nombre.
        $old = $null
        if (Test-Path -LiteralPath $Exe) {
            for ($i = 1; -not $old -or (Test-Path -LiteralPath $old); $i++) {
                $old = "$Exe.old"
                if ($i -gt 1) { $old += $i }
                Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
            }
            Move-Item -LiteralPath $Exe $old
        }
        try { Move-Item -LiteralPath $staged $Exe }
        catch {
            # Que nunca quede sin adarve.exe.
            if ($old) { Move-Item -LiteralPath $old $Exe }
            throw
        }
        Get-ChildItem -LiteralPath $dir -Filter 'adarve.exe.old*' | Remove-Item -Force -ErrorAction SilentlyContinue
        return $got
    } finally {
        Remove-Item -LiteralPath $staged -Force -ErrorAction SilentlyContinue
    }
}

# Test-Signature comprueba la firma de checksums.txt (ECDSA P-256 sobre SHA-256,
# en DER) con las claves de $ReleaseKeys: vale la de cualquiera.
function Test-Signature([byte[]]$Sums, [byte[]]$Sig) {
    if (-not $Sig) {
        if (-not $Insecure) { throw (Es 'La release no esta~ firmada (falta checksums.txt.sig). Para instalar igualmente una versio~n sin firma, usa -Insecure') }
        Write-Warn 'Release sin firma: solo se verifica la suma SHA-256 (-Insecure)'
        return
    }
    $hash = (New-Object System.Security.Cryptography.SHA256CryptoServiceProvider).ComputeHash($Sums)
    $rs = $null
    try { $rs = ConvertFrom-DerSignature $Sig } catch { }
    foreach ($key in $ReleaseKeys) {
        if ($rs -and (Test-Ecdsa -Key $key -Hash $hash -Sig $rs)) {
            Write-Ok 'Firma de la release verificada'
            return
        }
    }
    throw (Es 'La firma de checksums.txt no es va~lida: la release no la publico~ Adarve o se ha manipulado. Instalacio~n abortada.')
}

# Test-Ecdsa usa las clases CNG, que existen desde .NET 3.5: ECParameters
# necesita .NET 4.7, y en Windows Server 2016, que trae el 4.6, el instalador no
# funcionaba.
function Test-Ecdsa([string]$Key, [byte[]]$Hash, [byte[]]$Sig) {
    # BCRYPT_ECCKEY_BLOB: la marca 'ECS1' (P-256), 32 bytes por coordenada, X e Y.
    [byte[]]$blob = [byte[]](0x45, 0x43, 0x53, 0x31, 32, 0, 0, 0) + [Convert]::FromBase64String($Key)
    $cng = [System.Security.Cryptography.CngKey]::Import($blob, [System.Security.Cryptography.CngKeyBlobFormat]::EccPublicBlob)
    $ec = New-Object System.Security.Cryptography.ECDsaCng -ArgumentList $cng
    try { return $ec.VerifyHash($Hash, $Sig) } finally { $ec.Dispose(); $cng.Dispose() }
}

# ConvertFrom-DerSignature pasa una firma ECDSA de DER (lo que escribe
# openssl) a r||s de 32 bytes cada uno (lo que espera .NET).
function ConvertFrom-DerSignature([byte[]]$Der) {
    if ($Der.Length -lt 8 -or $Der[0] -ne 0x30) { throw 'DER' }
    $i = 2
    if ($Der[1] -band 0x80) { $i += $Der[1] -band 0x7f }
    $out = New-Object byte[] 64
    foreach ($half in 0, 1) {
        if ($i + 2 -gt $Der.Length -or $Der[$i] -ne 0x02) { throw 'DER' }
        $len = [int]$Der[$i + 1]
        if ($len -lt 1 -or $i + 2 + $len -gt $Der.Length) { throw 'DER' }
        $skip = [Math]::Max(0, $len - 32)
        for ($k = 0; $k -lt $skip; $k++) { if ($Der[$i + 2 + $k] -ne 0) { throw 'DER' } }
        $n = $len - $skip
        [Array]::Copy($Der, $i + 2 + $skip, $out, $half * 32 + (32 - $n), $n)
        $i += 2 + $len
    }
    return ,$out
}

function Test-Checksum([string]$File, [string]$Asset, [string]$Sums) {
    $want = $null
    foreach ($line in ($Sums -split "`r?`n")) {
        $parts = $line.Trim() -split '\s+'
        if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $Asset) { $want = $parts[0].ToLower() }
    }
    if (-not $want) { throw "checksums.txt no contiene $Asset" }
    $got = (Get-FileHash -Algorithm SHA256 -Path $File).Hash.ToLower()
    if ($got -ne $want) { throw ((Es 'La suma SHA-256 no coincide (esperada {0}, obtenida {1}). Instalacio~n abortada.') -f $want, $got) }
    Write-Ok 'Suma SHA-256 verificada'
}

# Edit-MachinePath pone o quita una carpeta del PATH del sistema. No usa
# [Environment]::Get/SetEnvironmentVariable porque expanden el resto: entradas
# como %SystemRoot%\System32 se guardaban ya resueltas y como texto normal.
function Edit-MachinePath([string]$Add, [string]$Remove) {
    $key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('SYSTEM\CurrentControlSet\Control\Session Manager\Environment', $true)
    try { $changed = Edit-PathValue -Key $key -Add $Add -Remove $Remove } finally { $key.Close() }
    # Esto solo avisa a los programas abiertos: la variable que borra no existe.
    if ($changed) { [Environment]::SetEnvironmentVariable('ADARVE_SIN_USO', $null, 'Machine') }
    return $changed
}

function Edit-PathValue($Key, [string]$Add, [string]$Remove) {
    $raw = [string]$Key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $is = { param($entry, $dir) $dir -and [Environment]::ExpandEnvironmentVariables($entry).TrimEnd('\') -eq $dir.TrimEnd('\') }
    $parts = @($raw -split ';' | Where-Object { $_ })
    $new = @($parts | Where-Object { -not (& $is $_ $Remove) })
    if ($Add -and -not ($new | Where-Object { & $is $_ $Add })) { $new += $Add }
    if (($new -join ';') -eq ($parts -join ';')) { return $false }
    $kind = 'ExpandString'
    if ($raw) { $kind = $Key.GetValueKind('Path') }
    $Key.SetValue('Path', ($new -join ';'), $kind)
    return $true
}

function Add-ToMachinePath([string]$Dir) {
    if (Edit-MachinePath -Add $Dir) { Write-Ok ((Es '{0} an~adido al PATH del sistema') -f $Dir) }
    if (($env:Path -split ';') -notcontains $Dir) { $env:Path = "$env:Path;$Dir" }
}

# Adarve se llamaba antes Bastion: retira el ejecutable antiguo y pasa la ronda
# diaria al nombre nuevo, a la misma hora. Si estaba desactivada, no se activa.
# Las carpetas de datos las traslada "adarve init".
function Remove-Bastion([string]$Exe) {
    $old = Get-ScheduledTask -TaskPath '\Bastion\' -TaskName 'Escaneo diario' -ErrorAction SilentlyContinue
    if ($old) {
        $at = Get-TaskTime $old
        if ($at) {
            # "schedule enable" retira la tarea de Bastion.
            & $Exe schedule enable --at $at | Out-Null
            if ($LASTEXITCODE -eq 0) { Write-Ok ((Es 'Ana~lisis diario de Bastion pasado a Adarve ({0})') -f $at) }
            else { Write-Warn ((Es "No se pudo pasar el ana~lisis diario de Bastion: ejecuta 'adarve schedule enable --at {0}'") -f $at) }
        }
        # Aunque no se haya podido programar Adarve, la tarea de Bastion se
        # retira: su bastion.exe se borra justo debajo.
        Get-ScheduledTask -TaskPath '\Bastion\' -TaskName 'Escaneo diario' -ErrorAction SilentlyContinue |
            Unregister-ScheduledTask -Confirm:$false -ErrorAction SilentlyContinue
    }
    Remove-Item 'HKLM:\SYSTEM\CurrentControlSet\Services\EventLog\Application\Bastion' -Recurse -ErrorAction SilentlyContinue
    $oldDir = Join-Path (Get-ProgramFiles) 'Bastion'
    if (Test-Path -LiteralPath (Join-Path $oldDir 'bastion.exe')) {
        Remove-Item -Recurse -Force -LiteralPath $oldDir -ErrorAction SilentlyContinue
        if (-not (Test-Path -LiteralPath $oldDir)) { Write-Ok "Retirado $oldDir (Bastion es ahora Adarve)" }
        else { Write-Warn ((Es 'No se pudo borrar {0} (?~bastion.exe en uso?): bo~rralo a mano') -f $oldDir) }
    }
    [void](Edit-MachinePath -Remove $oldDir)
}

# Get-TaskTime es la hora (HH:mm) de una tarea diaria, o nada si no se ejecuta.
function Get-TaskTime($Task) {
    if ("$($Task.State)" -eq 'Disabled') { return $null }
    $t = @($Task.Triggers)[0]
    if (-not $t -or -not $t.StartBoundary) { return '09:00' }
    # Los dos puntos de 'HH:mm' dependen del idioma: en Finlandia, 07.45.
    return ([datetime]$t.StartBoundary).ToString('HH:mm', [Globalization.CultureInfo]::InvariantCulture)
}

function Uninstall-Adarve([string]$InstallDir, [string]$DataDir) {
    # Un dead-man switch armado es lo que devuelve el acceso remoto si el cambio
    # lo ha cortado: desinstalar lo quita y el cambio se queda.
    $armed = @(Get-ScheduledTask -TaskPath '\Adarve\' -ErrorAction SilentlyContinue | Where-Object { $_.TaskName -like 'Dead-man *' })
    if ($armed -and -not $Force) {
        throw (Es 'Hay un cambio del acceso remoto sin confirmar. Si no se confirma, se deshara~ solo; para deshacerlo ya: adarve rollback. Despue~s, vuelve a desinstalar (con -Force se desinstala ya y el cambio se queda).')
    }
    Write-Step 'Desinstalando Adarve'
    $task = Get-ScheduledTask -TaskPath '\Adarve\' -TaskName 'Escaneo diario' -ErrorAction SilentlyContinue
    if ($task) {
        $task | Unregister-ScheduledTask -Confirm:$false
        Write-Ok (Es 'Quitado el ana~lisis programado')
    }
    foreach ($t in $armed) {
        Stop-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName -ErrorAction SilentlyContinue
        $t | Unregister-ScheduledTask -Confirm:$false
    }
    Remove-Item 'HKLM:\SYSTEM\CurrentControlSet\Services\EventLog\Application\Adarve' -Recurse -ErrorAction SilentlyContinue
    if (Test-Path $InstallDir) {
        Remove-Item -Recurse -Force $InstallDir
        Write-Ok "Eliminado $InstallDir"
    } else {
        Write-Warn ((Es 'No se encontro~ {0}') -f $InstallDir)
    }
    [void](Edit-MachinePath -Remove $InstallDir)
    if ($Purge) {
        Remove-Item -Recurse -Force $DataDir -ErrorAction SilentlyContinue
        Write-Ok "Eliminado $DataDir"
    } else {
        Write-Host ((Es '  Se conservan la configuracio~n y los informes en {0}. Usa -Purge para borrarlos.') -f $DataDir) -ForegroundColor DarkGray
    }
}

function Write-Banner {
    Write-Host ''
    Write-Host '  ADARVE' -ForegroundColor Cyan -NoNewline
    Write-Host '  hardening para Windows, Windows Server y Linux' -ForegroundColor DarkGray
    Write-Host ''
}
function Write-Step([string]$m) { Write-Host '==> ' -ForegroundColor Cyan -NoNewline; Write-Host $m -ForegroundColor White }
function Write-Ok([string]$m)   { Write-Host '  [OK] ' -ForegroundColor Green -NoNewline; Write-Host $m }
function Write-Warn([string]$m) { Write-Host '  [!] ' -ForegroundColor Yellow -NoNewline; Write-Host $m }

function Write-Summary {
    Write-Host ''
    Write-Host (Es '  Adarve esta~ listo.') -ForegroundColor Green
    Write-Host ''
    Write-Host (Es '  Comandos u~tiles (PowerShell como administrador)')
    Write-Host '    adarve scan                 auditar el equipo'
    Write-Host '    adarve scan --save --open   informe visual (HTML)'
    Write-Host (Es '    adarve rules show <ID>      detalle y remediacio~n de un control')
    Write-Host '    adarve update               actualizar Adarve y sus reglas'
    Write-Host ''
    Write-Host '  Vuelve a ejecutar este mismo comando en cualquier momento para actualizar.' -ForegroundColor DarkGray
    Write-Host ''
}

if ($env:ADARVE_NO_SCAN -eq '1') { $NoScan = [switch]$true }

try {
    Install-Adarve
} catch {
    Write-Host ''
    Write-Host "  [ERROR] $($_.Exception.Message)" -ForegroundColor Red
    Write-Host ''
    # Con "irm | iex" no hay fichero de script y exit cierra la ventana del
    # usuario: solo se deja $LASTEXITCODE. Con -File, exit 1 para el que
    # automatiza.
    $global:LASTEXITCODE = 1
    if ($PSCommandPath) { exit 1 }
}
