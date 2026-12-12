<#
.SYNOPSIS
  Bluemine 本体と Windows / Linux 版の実行ファイルで使用する Go のライセンス表示を更新します。
.DESCRIPTION
  引数はありません。使用する依存モジュールの取得後に実行してください。
  モジュールの更新時は生成結果に加え、利用するサブパッケージ固有の表示も確認してください。
.OUTPUTS
  返り値はありません。依存関係または原文の取得に失敗すると例外を送出します。
#>
$ErrorActionPreference = 'Stop'
$savedOS, $savedArch, $savedCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
try {
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $goVersion = go env GOVERSION
    $goRoot = go env GOROOT
    if (-not $goVersion -or -not $goRoot) { throw 'Go の配布情報を取得できませんでした。' }

    # ----------------------------------------
    # テスト用の依存関係は除き、両方の配布先で使われるモジュールの和集合を求めます。
    $format = '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}'
    $targets = @{}
    foreach ($platform in 'windows', 'linux') {
        $env:GOOS = $platform
        $dependencies = go list -mod=readonly -deps -f $format .
        if ($LASTEXITCODE -ne 0) { throw "$platform 版の依存関係を確認できませんでした。" }
        foreach ($dependency in ($dependencies | Sort-Object -Unique -CaseSensitive)) {
            $targets[$dependency] += @($platform)
        }
    }
    $modules = @("Go|$goVersion|$goRoot") + @($targets.Keys | Sort-Object -CaseSensitive)

    # ----------------------------------------
    # モジュール直下のライセンスに、同梱された追加の著作権表示や特許条項を添えます。
    $entries = foreach ($module in $modules) {
        $name, $version, $directory = $module.Split('|')
        $primary = Join-Path $directory 'LICENSE'
        $notice = [IO.File]::ReadAllText($primary)
        if (-not $version -or -not $notice.Trim()) { throw "$name のバージョンまたは原文が空です。" }
        $license = if ($notice -match 'Permission is hereby granted, free of charge') {
            'MIT'
        } elseif ($notice -match 'Redistribution and use in source and binary forms' -and
                  $notice -match 'Redistributions in binary form' -and $notice -match 'Neither the name') {
            'BSD-3-Clause'
        } else {
            '原文参照'
        }
        $extra = Get-ChildItem -LiteralPath $directory -File | Where-Object {
            $_.Name -match '^(AUTHORS|PATENTS|NOTICE|COPYING|COPYRIGHT)([.-].*)?$|^LICENSE[.-]|-LICENSE$'
        } | Sort-Object Name
        foreach ($file in $extra) {
            $notice += "`n--- $($file.Name) ---`n`n" + [IO.File]::ReadAllText($file.FullName)
        }
        if ($extra.Name -contains 'COPYRIGHT-MUSL' -or $extra.Name -contains 'SQLITE-LICENSE') {
            $license += ' ほか'
        }
        $entry = [ordered]@{
            name = $name
            version = $version
            license = $license
            notice = $notice.Replace("`r`n", "`n")
        }
        if ($targets[$module].Count -eq 1) {
            $entry.description = if ($targets[$module][0] -eq 'linux') { 'Linux 版のみ' } else { 'Windows 版のみ' }
        }
        $entry | ConvertTo-Json -Compress
    }

    # ----------------------------------------
    # 本体の原文は改行を含めてそのまま複製し、一覧はモジュールごとに改行して保存します。
    $output = Join-Path (Get-Location) 'internal/web/notices'
    [void][IO.Directory]::CreateDirectory($output)
    $json = "[`n" + ($entries -join ",`n") + "`n]`n"
    # Windows PowerShell 5.1 と PowerShell 7 の JSON エスケープの差を吸収します。
    $json = $json.Replace('<','\u003c').Replace('>','\u003e').Replace('&','\u0026').Replace("'","\u0027")
    [IO.File]::WriteAllText((Join-Path $output 'go.json'), $json, [Text.UTF8Encoding]::new($false))
    Copy-Item -LiteralPath 'LICENSE' -Destination (Join-Path $output 'bluemine.txt') -Force
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $savedOS, $savedArch, $savedCGO
    Pop-Location
}
