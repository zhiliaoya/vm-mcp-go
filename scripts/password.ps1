param([string]$Title = '请输入密码')

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()

Add-Type -TypeDefinition @"
using System;
using System.Windows.Forms;
public class OwnerWindow : IWin32Window {
    public IntPtr Handle { get; set; }
    public OwnerWindow(IntPtr h) { Handle = h; }
}
"@ -ReferencedAssemblies System.Windows.Forms -ErrorAction SilentlyContinue

function Get-AncestorWindowHandle {
    $current = [int]$PID
    for ($i = 0; $i -lt 10; $i++) {
        $info = Get-CimInstance Win32_Process -Filter "ProcessId=$current" -ErrorAction SilentlyContinue
        if (-not $info -or -not $info.ParentProcessId) { break }
        $parentId = [int]$info.ParentProcessId
        if ($parentId -le 4) { break }
        $proc = Get-Process -Id $parentId -ErrorAction SilentlyContinue
        if ($proc -and $proc.MainWindowHandle -ne 0) { return $proc.MainWindowHandle }
        $current = $parentId
    }
    return [IntPtr]::Zero
}

$form = New-Object System.Windows.Forms.Form
$form.Text = $Title
$form.ClientSize = New-Object System.Drawing.Size(400, 150)
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $false

$label = New-Object System.Windows.Forms.Label
$label.Text = '密码：'
$label.Location = New-Object System.Drawing.Point(20, 28)
$label.AutoSize = $true
$form.Controls.Add($label)

$txt = New-Object System.Windows.Forms.TextBox
$txt.Location = New-Object System.Drawing.Point(80, 25)
$txt.Size = New-Object System.Drawing.Size(290, 24)
$txt.UseSystemPasswordChar = $true
$form.Controls.Add($txt)

$ok = New-Object System.Windows.Forms.Button
$ok.Text = '确定'
$ok.Location = New-Object System.Drawing.Point(200, 95)
$ok.Size = New-Object System.Drawing.Size(80, 28)
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$form.Controls.Add($ok)
$form.AcceptButton = $ok

$cancel = New-Object System.Windows.Forms.Button
$cancel.Text = '取消'
$cancel.Location = New-Object System.Drawing.Point(290, 95)
$cancel.Size = New-Object System.Drawing.Size(80, 28)
$cancel.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$form.Controls.Add($cancel)
$form.CancelButton = $cancel

$handle = Get-AncestorWindowHandle
if ($handle -ne [IntPtr]::Zero) {
    $form.StartPosition = 'CenterParent'
    $result = $form.ShowDialog((New-Object OwnerWindow($handle)))
} else {
    $form.StartPosition = 'CenterScreen'
    $result = $form.ShowDialog()
}

if ($result -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::Out.Write($txt.Text)
    exit 0
}
exit 1
