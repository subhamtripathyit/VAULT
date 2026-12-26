$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw 'Install Docker Desktop and start it before running VAULT.'
    }
    docker info --format '{{.ServerVersion}}' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Start Docker Desktop and wait for its engine.' }

    if (-not (Test-Path -LiteralPath '.env')) {
        $project = (Read-Host 'Supabase project URL (https://PROJECT.supabase.co)').Trim().TrimEnd('/')
        $publicKey = (Read-Host 'Supabase publishable key (sb_publishable_...)').Trim()
        $owner = (Read-Host 'Owner UUID from Authentication > Users').Trim().ToLowerInvariant()
        $session = (Read-Host 'Session pooler URI with [YOUR-PASSWORD] still in it').Trim()
        if ($project -notmatch '^https://[a-z0-9]+\.supabase\.co$') { throw 'Enter the hosted Supabase project URL.' }
        if ($publicKey -notmatch '^sb_publishable_[A-Za-z0-9_-]+$') { throw 'Copy the publishable key from Supabase.' }
        if ($owner -notmatch '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$') { throw 'Enter the owner UUID.' }
        $ref = ([uri]$project).Host.Split('.')[0]
        $pattern = '^postgres(?:ql)?://postgres\.' + [regex]::Escape($ref) + ':\[YOUR-(?:DATABASE-)?PASSWORD\]@[a-zA-Z0-9.-]+\.pooler\.supabase\.com:5432/postgres(?:\?sslmode=(?:require|verify-full))?$'
        if ($session -notmatch $pattern) { throw 'Copy the Session pooler URI for the same project. Leave the password placeholder intact.' }
        $secret = Read-Host 'Supabase database password' -AsSecureString
        $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
        try {
            $encoded = [uri]::EscapeDataString([Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr))
            if (-not $encoded) { throw 'A database password is required.' }
            $databaseUrl = $session.Replace('[YOUR-PASSWORD]', $encoded).Replace('[YOUR-DATABASE-PASSWORD]', $encoded)
            if (-not $databaseUrl.Contains('?')) { $databaseUrl += '?sslmode=require' }
            $lines = @(
                "SUPABASE_URL=$project"
                "SUPABASE_PUBLISHABLE_KEY=$publicKey"
                "VAULT_OWNER_ID=$owner"
                "DATABASE_URL=$databaseUrl"
                'FRONTEND_ORIGIN=http://localhost:5173'
                'PORT=8080'
            )
            [IO.File]::WriteAllLines((Join-Path $PSScriptRoot '.env'), $lines, [Text.UTF8Encoding]::new($false))
        } finally {
            [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
            $secret.Dispose()
            Remove-Variable encoded,databaseUrl,lines -ErrorAction SilentlyContinue
        }
        Write-Host 'Saved local settings to .env.'
    }

    docker compose up --build --detach
    if ($LASTEXITCODE -ne 0) { throw 'Compose could not start VAULT. Check the Docker output above.' }
    $healthy = $false
    for ($attempt = 0; $attempt -lt 25; $attempt++) {
        try {
            $api = Invoke-RestMethod 'http://127.0.0.1:8080/health' -TimeoutSec 2
            $web = Invoke-WebRequest 'http://127.0.0.1:5173' -UseBasicParsing -TimeoutSec 2
            if ($api.status -eq 'ok' -and $web.StatusCode -eq 200) {
                $healthy = $true
                break
            }
        } catch { Start-Sleep -Seconds 1 }
    }
    if (-not $healthy) {
        docker compose logs --tail 25 api frontend
        throw 'VAULT did not become ready. Check your settings and the logs above.'
    }
    Start-Process 'http://localhost:5173'
    Write-Host 'VAULT is running at http://localhost:5173. To stop it, run docker compose down.'
} finally {
    Pop-Location
}
