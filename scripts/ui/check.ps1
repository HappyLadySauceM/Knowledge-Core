param(
    [ValidateSet('workspace', 'publishing')][string]$Check = 'workspace',
    [string]$Session = 'kc-workspace'
)
$ErrorActionPreference = 'Stop'
# Locate the CLI through its package runner; native Node avoids Windows batch argument limits.
# 通过包执行器定位 CLI；原生 Node 避免 Windows 批处理参数长度限制。
$locations = & npx.cmd --yes --package '@playwright/cli' -c 'where playwright-cli'
if ($LASTEXITCODE -ne 0) { throw 'Playwright CLI discovery failed' }
$shim = $locations | Where-Object { $_ -like '*.cmd' } | Select-Object -First 1
$cli = [IO.Path]::GetFullPath((Join-Path (Split-Path $shim) '../@playwright/cli/playwright-cli.js'))
$source = ((Get-Content (Join-Path $PSScriptRoot "$Check-check.js") | Where-Object { $_ -notmatch '^\s*//' }) -join ' ').Trim().TrimEnd(';')
$code = "async (page) => { await page.evaluate(() => window.__uiCheck = {running:true}); try { const result = await ($source)(page); await page.evaluate(value => window.__uiCheck = value, result); return result; } catch (error) { await page.evaluate(message => window.__uiCheck = {error:message}, error.message); throw error; } }"
$codeFile = Join-Path ([IO.Path]::GetTempPath()) ("knowledge-core-ui-" + [guid]::NewGuid().ToString('N') + '.js')
try {
    [IO.File]::WriteAllText($codeFile, $code, [Text.UTF8Encoding]::new($false))
    & node $cli "-s=$Session" run-code --filename $codeFile
    if ($LASTEXITCODE -ne 0) { throw 'Browser check failed' }
} finally {
    Remove-Item -LiteralPath $codeFile -ErrorAction SilentlyContinue
}
# A handled modal can yield CLI output before the async check ends; read the durable page result.
# 已处理的弹窗可能令 CLI 提前返回输出；继续读取页面中的检查结果。
for ($attempt = 0; $attempt -lt 20; $attempt++) {
    $result = & node $cli "-s=$Session" --raw eval 'window.__uiCheck'
    if ($LASTEXITCODE -ne 0) { throw 'Browser result retrieval failed' }
    $json = ($result -join "`n").Trim()
    if ($json -eq 'undefined') { Start-Sleep -Milliseconds 1000; continue }
    $state = $json | ConvertFrom-Json
    if ($state.error) { throw $state.error }
    if ($state.passed) { $result; exit 0 }
    Start-Sleep -Milliseconds 1000
}
throw 'Browser check did not complete'
