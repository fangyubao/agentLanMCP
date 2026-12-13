param(
    [Parameter(Mandatory = $true)]
    [string]$SourceZip,
    [string]$RepoDir = ".\agentLanMCP"
)

$ErrorActionPreference = "Stop"
$RepoUrl = "https://github.com/fangyubao/agentLanMCP.git"

if (-not (Test-Path -LiteralPath $SourceZip)) { throw "Source ZIP not found: $SourceZip" }
if (-not (Get-Command git -ErrorAction SilentlyContinue)) { throw "Install Git for Windows first." }
if (-not (Get-Command robocopy -ErrorAction SilentlyContinue)) { throw "robocopy is required (built into Windows)." }

if (-not (Test-Path -LiteralPath $RepoDir)) {
    git clone $RepoUrl $RepoDir
    if ($LASTEXITCODE -ne 0) { throw "git clone failed" }
}
elseif (-not (Test-Path -LiteralPath (Join-Path $RepoDir ".git"))) {
    throw "RepoDir exists but is not a Git repository."
}

$RepoDir = (Resolve-Path -LiteralPath $RepoDir).Path
$temp = Join-Path $env:TEMP ("agentLanMCP-src-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $temp | Out-Null

try {
    Expand-Archive -LiteralPath (Resolve-Path -LiteralPath $SourceZip).Path -DestinationPath $temp -Force
    $sourceRoot = Join-Path $temp "lan-agent-mesh"
    if (-not (Test-Path -LiteralPath $sourceRoot)) { throw "ZIP does not contain lan-agent-mesh/." }

    & robocopy $sourceRoot $RepoDir /E /R:1 /W:1 /XD .git
    if ($LASTEXITCODE -ge 8) { throw "robocopy failed with exit code $LASTEXITCODE" }

    Push-Location $RepoDir
    try {
        git switch main
        if ($LASTEXITCODE -ne 0) { throw "Could not switch to main." }
        git add -A
        if ($LASTEXITCODE -ne 0) { throw "git add failed." }

        git diff --cached --quiet
        if ($LASTEXITCODE -eq 0) {
            Write-Host "No changes to commit."
        } else {
            git commit -m "Add LAN Agent Mesh source v0.2.0-beta.1"
            if ($LASTEXITCODE -ne 0) { throw "git commit failed." }
        }

        git push -u origin main
        if ($LASTEXITCODE -ne 0) { throw "git push failed. Check GitHub authentication." }
    } finally {
        Pop-Location
    }
    Write-Host "Source push completed: https://github.com/fangyubao/agentLanMCP"
} finally {
    Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
}