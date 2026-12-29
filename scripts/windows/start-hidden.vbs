' proxybox hidden launcher (Windows)
' Double-click this file to run proxybox in the background (no console window).
' No admin rights required, does NOT register auto-start.
' Place this file in the same directory as proxybox.exe.

Option Explicit

Dim fso, sh, dir, bin, args, folder, f, name
Set fso = CreateObject("Scripting.FileSystemObject")
Set sh  = CreateObject("WScript.Shell")

dir = fso.GetParentFolderName(WScript.ScriptFullName)
bin = dir & "\proxybox.exe"

If Not fso.FileExists(bin) Then
    ' fall back to proxybox-*.exe (e.g. proxybox-windows-amd64.exe)
    Set folder = fso.GetFolder(dir)
    For Each f In folder.Files
        name = f.Name
        If Left(name, 8) = "proxybox" And Right(name, 4) = ".exe" Then
            bin = f.Path
            Exit For
        End If
    Next
End If

If Not fso.FileExists(bin) Then
    MsgBox "Binary not found: proxybox.exe / proxybox-*.exe in " & dir, vbExclamation, "proxybox"
    WScript.Quit 1
End If

' ---- edit these to match your setup ----
Dim listen, udpRange, user, pass
listen   = "0.0.0.0:8888"
udpRange = "20000:21000"
user     = "myuser"
pass     = "mypass"
' ---------------------------------------

args = "-listen " & listen
If udpRange <> "" Then args = args & " -udp-port-range " & udpRange
If user <> "" And pass <> "" Then args = args & " -user " & user & " -pass " & pass

' 0 = hidden window, False = don't wait
sh.Run """" & bin & """ " & args, 0, False
