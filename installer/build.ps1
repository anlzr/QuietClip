$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $out = Join-Path (Get-Location) '.build\v11'
    $app = Join-Path $out 'QuietClip.exe'
    $sha = (Get-FileHash -LiteralPath $app -Algorithm SHA256).Hash
    $constants = Join-Path $out 'Build.cs'
    ('internal static class Build { internal const string Hash="'+$sha+'"; }') | Set-Content -LiteralPath $constants -Encoding UTF8
    $csc = "$env:SystemRoot\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
    $flags = @('/nologo','/optimize+','/platform:x64','/codepage:65001','/r:System.Windows.Forms.dll','/r:System.Drawing.dll','/r:Microsoft.CSharp.dll',"/resource:$app,QuietClip.exe")
    & $csc @flags /target:winexe "/out:$out\QuietClip-1.1-Setup.exe" $constants installer\Update.cs installer\Program.cs
    if($LASTEXITCODE -ne 0){throw 'Setup build failed'}
    if(Test-Path 'installer\Verify.cs'){
        & $csc @flags /target:exe /define:QA "/out:$out\CheckUpdate.exe" $constants installer\Update.cs installer\Verify.cs
        if($LASTEXITCODE -ne 0){throw 'Tests build failed'}
    }
    Get-FileHash "$out\QuietClip-1.1-Setup.exe" | Format-List Hash
} finally {
    Pop-Location
}
