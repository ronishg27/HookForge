Run this on terminal to set the encryption key

```bash

$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
$keyBytes = New-Object byte[] 32
$rng.GetBytes($keyBytes)

$key = [Convert]::ToBase64String($keyBytes)

Add-Content .env "WEBHOOK_ENCRYPTION_KEY=$key"

$rng.Dispose()
[Array]::Clear($keyBytes, 0, $keyBytes.Length)
Remove-Variable key
```
