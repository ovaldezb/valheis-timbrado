# Runbook: configuración de GitHub

Lo ejecuta una vez un administrador del repositorio. **Orden**: pasos 1 y 2 de este runbook, después
[bootstrap.md](./bootstrap.md) y al final los pasos 3 a 6.

Necesitas `gh` autenticado como administrador (`gh auth status`). Los comandos usan:

```bash
export ORG=<organización o usuario> REPO=<repositorio>
```

## Requisitos

- **Repositorio público.** Con el plan gratuito, los environments con secretos y los revisores
  obligatorios (FR-005) solo existen en repositorios públicos
  ([documentación](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments)).
  Si se vuelve privado sin GitHub Enterprise, **producción pierde la aprobación manual**: no lo cambies
  sin decidir antes una alternativa y enmendar la constitución.
- **Dos personas**: una abre el PR o crea el tag y la otra aprueba. En una cuenta personal solo el dueño
  es administrador, así que el dueño crea los tags y el colaborador aprueba producción.

Público significa que cualquiera ve el código, los specs, los PR y los **logs de Actions**. No se publica
información de clientes, correos, precios, ids de cuenta ni secretos. Sin archivo `LICENSE`, el código se
puede ver, pero no se concede permiso para usarlo.

## 1. Crear el repositorio

Antes del primer commit, cada persona configura un correo noreply, porque el autor de cada commit queda
público:

```bash
git config user.email "$(gh api user --jq '"\(.id)+\(.login)@users.noreply.github.com"')"
git add -A && git commit -m "Base del proyecto"
```

**Antes del primer push**, revisa qué se va a publicar: no deben aparecer `clientes/` ni cotizaciones, el
autor debe ser el correo noreply y gitleaks debe salir limpio.

```bash
git ls-files
git log --format='%an <%ae>'
docker run --rm -v "$PWD:/repo" zricethezav/gitleaks:v8.28.0 git /repo --config /repo/.gitleaks.toml --redact
```

Crea el repositorio y sube `main`. Es el único push directo: el ruleset del paso 3 los bloquea después.

```bash
gh repo create "$ORG/$REPO" --public --source=. --remote=origin --push
gh api -X PATCH "repos/$ORG/$REPO" --input - <<JSON
{"security_and_analysis": {"secret_scanning": {"status": "enabled"},
                           "secret_scanning_push_protection": {"status": "enabled"}}}
JSON
```

En **Settings → Actions → General**:
- **Approval for running fork pull request workflows**: *Require approval for all external contributors*.
- **Workflow permissions**: *Read repository contents*, sin permitir que Actions apruebe PR.

En **Settings → Collaborators**, agrega a la segunda persona.

El nombre debe quedar definitivo: renombrarlo, transferirlo o recrearlo cambia el claim `sub` y obliga a
actualizar la plantilla de arranque.

## 2. Personalizar el claim `sub` de OIDC

Debe hacerse **antes** de desplegar la plantilla de arranque.

```bash
gh api -X PUT "repos/$ORG/$REPO/actions/oidc/customization/sub" \
  -F use_default=false \
  -f 'include_claim_keys[]=repo' -f 'include_claim_keys[]=context' -f 'include_claim_keys[]=ref'

gh api "repos/$ORG/$REPO/actions/oidc/customization/sub"
gh api "repos/$ORG/$REPO" --jq '"GitHubOrg=\(.owner.login) GitHubOrgId=\(.owner.id) GitHubRepo=\(.name) GitHubRepoId=\(.id)"'
```

Verifica en la segunda respuesta:
- `use_default: false` y las llaves `repo`, `context` y `ref`, en ese orden.
- Que el prefijo (`sub_claim_prefix`, si aparece) incluya los ids, con la forma
  `repo:<org>@<orgId>/<repo>@<repoId>`. Si no los incluye (repositorio anterior al 15 de julio de 2026),
  agrega `-F use_immutable_subject=true` al primer comando.

Guarda la línea del tercer comando: son los parámetros de [bootstrap.md](./bootstrap.md).

## 3. Ruleset de `main`

Los checks requeridos solo se pueden elegir con su nombre exacto, que aparece en el primer PR. Crea el
ruleset sin ellos, abre un PR y agrégalos después.

En **Settings → Rules → Rulesets → New branch ruleset**:
- Nombre `main`, estado **Active**, sin lista de *bypass*, destino *Default branch*.
- **Restrict deletions** y **Block force pushes**.
- **Require a pull request before merging**, con 1 aprobación.
- **Require status checks to pass**: los checks de `quality` y `package`, con el nombre que muestre el
  primer PR (se esperan `quality / quality` y `package`). Regístralos en ese PR.

Verificación: `git push origin main` directo se rechaza.

## 4. Ruleset de tags `v*`

En **Settings → Rules → Rulesets → New tag ruleset**:
- Nombre `releases`, estado **Active**, destino `v*`.
- Reglas **Restrict creations**, **Restrict updates** y **Restrict deletions**.
- *Bypass*: solo *Repository admin*. GitHub aplica el bypass a todo el ruleset, así que crea otro,
  `releases-inmutables`, con destino `v*`, solo **Restrict updates** y **Restrict deletions** y sin bypass.
  Así un administrador puede crear tags, pero nadie puede moverlos ni borrarlos.

## 5. Environments

En **Settings → Environments**, o con la API:

```bash
# ci: sin restricciones
gh api -X PUT "repos/$ORG/$REPO/environments/ci"

# pruebas: solo main
gh api -X PUT "repos/$ORG/$REPO/environments/pruebas" \
  -F 'deployment_branch_policy[protected_branches]=false' \
  -F 'deployment_branch_policy[custom_branch_policies]=true'
gh api -X POST "repos/$ORG/$REPO/environments/pruebas/deployment-branch-policies" \
  -f name=main -f type=branch

# produccion: solo tags v*, con revisores y sin auto-aprobación (basta una aprobación)
export REVIEWER_1=$(gh api "users/<usuario 1>" --jq .id) REVIEWER_2=$(gh api "users/<usuario 2>" --jq .id)
gh api -X PUT "repos/$ORG/$REPO/environments/produccion" --input - <<JSON
{
  "prevent_self_review": true,
  "reviewers": [{ "type": "User", "id": $REVIEWER_1 }, { "type": "User", "id": $REVIEWER_2 }],
  "deployment_branch_policy": { "protected_branches": false, "custom_branch_policies": true }
}
JSON
gh api -X POST "repos/$ORG/$REPO/environments/produccion/deployment-branch-policies" \
  -f name='v*' -f type=tag
```

En `produccion`, desactiva **Allow administrators to bypass configured protection rules**.

Verificación (debe mostrar los revisores y `prevent_self_review: true`):

```bash
gh api "repos/$ORG/$REPO/environments/produccion" --jq .protection_rules
gh api "repos/$ORG/$REPO/environments/produccion/deployment-branch-policies"
```

## 6. Secretos y variables

`SERVERLESS_ACCESS_KEY` es la única credencial estática permitida. Usa un access key distinto por
environment. `ALARM_EMAIL` no es una credencial, pero se guarda como secreto para que GitHub lo oculte en
los logs públicos. `gh` pide cada valor sin mostrarlo ni dejarlo en el historial:

```bash
for e in ci pruebas produccion; do gh secret set SERVERLESS_ACCESS_KEY --repo "$ORG/$REPO" --env "$e"; done
for e in pruebas produccion; do gh secret set ALARM_EMAIL --repo "$ORG/$REPO" --env "$e"; done
```

Las variables salen de los `Outputs` de [bootstrap.md](./bootstrap.md):

```bash
gh variable set AWS_ROLE_ARN --repo "$ORG/$REPO" --env ci --body "<GhaCiRoleArn>"
gh variable set AWS_REGION   --repo "$ORG/$REPO" --env ci --body us-east-1

gh variable set AWS_ROLE_ARN --repo "$ORG/$REPO" --env pruebas --body "<GhaDeployPruebasRoleArn>"
gh variable set AWS_REGION   --repo "$ORG/$REPO" --env pruebas --body us-east-1

gh variable set AWS_ROLE_ARN --repo "$ORG/$REPO" --env produccion --body "<GhaDeployProduccionRoleArn>"
gh variable set AWS_REGION   --repo "$ORG/$REPO" --env produccion --body us-west-1
```

Verificación: no debe existir ningún secreto con llaves de AWS.

```bash
for e in ci pruebas produccion; do echo "== $e"; gh secret list --repo "$ORG/$REPO" --env "$e"; gh variable list --repo "$ORG/$REPO" --env "$e"; done
gh secret list --repo "$ORG/$REPO"
```

## Si un job no obtiene credenciales de AWS

`Not authorized to perform sts:AssumeRoleWithWebIdentity` significa que el `sub` no coincide. Compara
lo que exige el rol con el formato del paso 2:

```bash
aws iam get-role --role-name valheis-timbrado-gha-ci \
  --query 'Role.AssumeRolePolicyDocument.Statement[0].Condition'
```

Causas habituales: ids o mayúsculas distintos, un repositorio renombrado o el paso 2 sin aplicar.
