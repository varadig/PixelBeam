# The handhelds get their address from DHCP: try the host name first.

# muOS answers a direct mDNS question even when the Windows resolver gets
# nothing; the device itself is the one that replies.
function Resolve-Mdns([string]$Name) {
    $query = [Collections.Generic.List[byte]]([byte[]](0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0))
    foreach ($label in $Name.Split('.')) {
        $query.Add($label.Length)
        $query.AddRange([Text.Encoding]::ASCII.GetBytes($label))
    }
    $query.AddRange([byte[]](0, 0, 1, 0x80, 1))
    $local = [Net.Dns]::GetHostAddresses([Net.Dns]::GetHostName()) | Where-Object AddressFamily -eq InterNetwork
    foreach ($ip in $local) {
        $udp = New-Object Net.Sockets.UdpClient((New-Object Net.IPEndPoint($ip, 0)))
        try {
            $udp.Client.ReceiveTimeout = 1500
            $null = $udp.Send($query.ToArray(), $query.Count, '224.0.0.251', 5353)
            $from = New-Object Net.IPEndPoint([Net.IPAddress]::Any, 0)
            $reply = $udp.Receive([ref]$from)
            # A response with at least one answer.
            if ($reply.Length -gt 12 -and ($reply[2] -band 0x80) -and ($reply[6] -or $reply[7])) { return "$($from.Address)" }
        }
        catch { Write-Verbose "$ip`: $_" }
        finally { $udp.Close() }
    }
}

function Find-DeviceHost([string]$Name, [string]$Fallback) {
    $tcp = New-Object Net.Sockets.TcpClient([Net.Sockets.AddressFamily]::InterNetworkV6)
    $tcp.Client.DualMode = $true
    try { if ($tcp.ConnectAsync($Name, 22).Wait(3000)) { return $Name } }
    catch { Write-Verbose "$Name`: $_" }
    finally { $tcp.Close() }
    $address = Resolve-Mdns $Name
    if ($address) { return $address }
    Write-Host "$Name does not answer, using $Fallback" -ForegroundColor Yellow
    $Fallback
}
