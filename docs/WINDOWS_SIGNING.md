# Windows release signing

The [Release workflow](../.github/workflows/release.yml) signs Windows x64 and ARM64 downloads with Microsoft Artifact Signing. The private key stays in Azure. The workflow stops before publication if the identity is missing or any signing, timestamp or verification step fails.

## One-time setup

1. [Create or select an Artifact Signing account](https://learn.microsoft.com/en-us/azure/artifact-signing/quickstart), complete identity validation and create a **Public Trust** certificate profile. Confirm eligibility and pricing before provisioning the service. Record the regional endpoint, account name and profile name.
2. Create a dedicated Microsoft Entra application and service principal. [Assign the Artifact Signing Certificate Profile Signer role](https://learn.microsoft.com/en-us/azure/artifact-signing/tutorial-assign-roles) to this principal at the scope of that one profile.
3. Add a [federated identity credential](https://docs.github.com/en/actions/security-for-github-actions/security-hardening-your-deployments/configuring-openid-connect-in-azure) to the application. Use the exact values below. Use the custom issuer option if a preset omits the numeric IDs.

   | Field | Value |
   | --- | --- |
   | Issuer | `https://token.actions.githubusercontent.com` |
   | Audience | `api://AzureADTokenExchange` |
   | Subject | `repo:AdamBrianBright@15821800/promocodes@1519554811:environment:windows-signing` |

   This repository uses [immutable OIDC subjects](https://docs.github.com/en/actions/reference/security/oidc#immutable-subject-claims). For a fork or a renamed repository, check the prefix with `gh api repos/{owner}/{repo}/actions/oidc/customization/sub --jq .sub_claim_prefix` and append `:environment:windows-signing`.
4. Open [Settings → Environments → windows-signing](https://github.com/AdamBrianBright/promocodes/settings/environments/32797375753/edit). Keep deployments restricted to version tags and the `main` branch for manual runs. Limit who can create release tags and change workflows. Add these six **environment variables**. No password, client secret, certificate file or private key is needed in GitHub.

   | Variable | Value |
   | --- | --- |
   | `AZURE_CLIENT_ID` | Application (client) ID of the Entra application |
   | `AZURE_TENANT_ID` | Directory (tenant) ID |
   | `AZURE_SUBSCRIPTION_ID` | Subscription containing the signing account |
   | `AZURE_SIGNING_ENDPOINT` | Account's regional endpoint, for example `https://eus.codesigning.azure.net` |
   | `AZURE_SIGNING_ACCOUNT` | Artifact Signing account name |
   | `AZURE_SIGNING_PROFILE` | Public Trust certificate profile name |

## Test before releasing

In **Actions → Release → Run workflow**, select `main`, supply a reviewed version tag and check **Test production signing without publishing a release**. This performs real signing operations and stores the signed packages as a workflow artifact for seven days. The publish job is skipped. Confirm that the signing and installation jobs pass before [pushing a new tag](../README.md#publishing-a-release).

The branch and pull request workflow exercises signing separately. A temporary code-signing certificate is trusted only on the disposable Windows runner. The test verifies both architectures, compares the installed x64 executable with the portable file, checks the uninstaller and verifies the checksums. It also checks rejection of unsigned, untimestamped, altered, incorrectly versioned and wrong-publisher files. The test certificate and private key are removed. A normal local `task release:snapshot` creates unsigned files without Azure access.

## What the release jobs check

- Only the signing job has `id-token: write`. It authenticates to Azure through GitHub OIDC. The [signing script](../build/windows-signing.ps1) checks the SHA-256 digest of the pinned [Microsoft client](https://www.nuget.org/packages/Microsoft.ArtifactSigning.Client/1.0.151) before using it with Windows SDK [SignTool](https://learn.microsoft.com/en-us/windows/win32/seccrypto/signtool).
- The signing job signs and timestamps each verified app with SHA-256 before [Inno Setup](https://jrsoftware.org/ishelp/topic_setup_signtool.htm) embeds it. Inno signs the setup program, temporary copies and uninstaller using the same profile.
- A fresh runner checks Windows trust, timestamps, version and publisher consistency. It installs and removes the package for its own architecture. Both this job and the publisher download the same signed artifact by ID and require the artifact digest to match.
- Only the publisher can write a GitHub Release. GoReleaser rechecks signatures, generates `checksums.txt` from the signed bytes and uploads those exact files. It never recompiles release executables.

To inspect downloads in PowerShell, run `Get-AuthenticodeSignature .\Promocodes*.exe | Format-List Path, Status, SignerCertificate, TimeStamperCertificate`. Check for `Valid`, the expected publisher and a timestamp certificate on each file. Compare `Get-FileHash .\Promocodes*.exe -Algorithm SHA256` with the release's `checksums.txt`.
