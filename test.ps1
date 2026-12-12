<#
.SYNOPSIS
  Bluemine のテストと静的検査を行い、通常のサーバーを起動します。
  Node.js 24 以上がある場合は日程・階層・表示テーマのテストも実行します。
.PARAMETER CheckOnly
  検査だけを行う場合に指定するスイッチ（SwitchParameter）です。
.OUTPUTS
  返り値はありません。失敗時は例外を送出します。
#>
param([switch]$CheckOnly)

$ErrorActionPreference = 'Stop'
Push-Location -LiteralPath $PSScriptRoot
try {
    go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw 'テストに失敗しました。' }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw '静的検査に失敗しました。' }

    # ----------------------------------------

    if ((Get-Command -Name node -CommandType Application -ErrorAction SilentlyContinue) -and
        [int](node -p "process.versions.node.split('.')[0]") -ge 24) {
        node --test tests/*.test.mjs
        if ($LASTEXITCODE -ne 0) { throw '日程・階層・表示テーマのテストに失敗しました。' }
    } else {
        Write-Host '日程・階層・表示テーマのテストを省略しました。実行には Node.js 24 以上を使用してください。'
    }

    # ----------------------------------------

    if (-not $CheckOnly) {
        go run .
        if ($LASTEXITCODE -ne 0) { throw 'サーバーを実行できませんでした。' }
    }
} finally {
    Pop-Location
}
