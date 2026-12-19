#Requires -RunAsAdministrator
[CmdletBinding()]
param([switch]$Remove)
$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'QuietClip.exe')).Path
$old = 'QuietClip-47831-Ethernet3-104'
$tcp = 'QuietClip-LAN-47831'
$mdns = 'QuietClip-LAN-MDNS-5353'
foreach ($name in @($old,$tcp,$mdns)) {
    $rule = Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue
    if ($rule -and (Get-NetFirewallApplicationFilter -AssociatedNetFirewallRule $rule).Program -ne $exe) {
        throw 'Rule belongs to another application'
    }
}
if ($Remove) {
    foreach ($name in @($tcp,$mdns,$old)) {
        if (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue) { Remove-NetFirewallRule -Name $name }
    }
    return
}
$params = @{
    Direction = 'Inbound'
    Action = 'Allow'
    Enabled = 'True'
    Profile = 'Public','Private'
    Program = $exe
    RemoteAddress = 'LocalSubnet'
    EdgeTraversalPolicy = 'Block'
}
if (!(Get-NetFirewallRule -Name $tcp -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule @params -Name $tcp -DisplayName 'QuietClip (local clipboard)' -Protocol TCP -LocalPort 47831 -LocalAddress '10.0.0.0/8','172.16.0.0/12','192.168.0.0/16' | Out-Null
}
if (!(Get-NetFirewallRule -Name $mdns -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule @params -Name $mdns -DisplayName 'QuietClip (local discovery)' -Protocol UDP -LocalPort 5353 -LocalAddress '224.0.0.251' | Out-Null
}
if (Get-NetFirewallRule -Name $old -ErrorAction SilentlyContinue) { Remove-NetFirewallRule -Name $old }
