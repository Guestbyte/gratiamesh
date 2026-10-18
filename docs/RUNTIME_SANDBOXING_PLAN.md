# RUNTIME_SANDBOXING_PLAN.md — Sandbox kernel-level para agentes GratiaMesh

> **Estado:** Plan de diseño. Documento vivo (se actualiza con benchmarks reales cuando se implementen).
> **Update 2026-08-25:** hardening P0–P2 de pods MCP **cerrado en local** (`securityContext`, emptyDir `/tmp`, NetworkPolicy, auth `/mcp`, `script_policy`/`egress`, validador estructural, MCP admin gate). Siguiente runtime: RuntimeClass gVisor/Kata cuando haya detonante. Ops: [`SANDBOX_ADMIN.md`](SANDBOX_ADMIN.md) · §13.6 / §14 [`SANDBOX_PLAN.md`](SANDBOX_PLAN.md).
> **Trigger (2026-07-02):** KubeCon talk Broadcom (Rajesh Kakodkar) + entrada de investigación en `TODO.md` ("Sandbox runtime para agentes").
> **Relación con otros planes:**
> - `SANDBOX_PLAN.md` §13.3 (Runtime isolation V1: seccomp + chroot) — este doc es la V2/V3.
> - `SANDBOX_PLAN.md` §13.6 Patrón 3 (gVisor YAML referencia rápida) — este doc es el detalle.
> - `TODO.md` "Sandbox runtime para agentes" — resumen ejecutivo; este doc es la implementación.

---

## TL;DR

**Recomendación:** 3 perfiles de deployment × 3 niveles de aislamiento. **gVisor como default para enterprise**, Kata/Firecracker para multi-tenant. Seccomp+chroot (V1 SANDBOX_PLAN) sigue siendo suficiente para OSS/PYME/educación.

**Estado del arte (2026-07):**

| Tecnología | Madurez | Overhead | Caso |
|---|---|---|---|
| **gVisor** | CNCF Graduated | ~10-20% | Default enterprise |
| **Kata Containers** | CNCF Graduated | ~5-15% | Multi-tenant con datos sensibles |
| **Firecracker** | CNCF Incubating | <5% | Serverless, scale-to-zero agresivo |
| **runsc** (gVisor standalone) | Production | ~10-20% | On-prem sin K8s |
| ~~Sysbox~~ | Deprecated 2024 | — | **NO usar** |

**Decisión cerrada:** gVisor es V2 (no se investiga más, se implementa cuando llegue detonante). Kata y Firecracker son **P3 / futuro**, documentados pero sin implementación. Seccomp+chroot es V1, ya en `SANDBOX_PLAN.md` §13.3.

**Sandboxing alone is not enough (2026-08-11):** este plan cubre **isolation** (kernel). No cubre **densidad** de flotas (eso es KEDA/`SANDBOX_PLAN` §6 o, en el ecosistema CNCF, agent-substrate — **diferido**, NN 04). Tampoco sustituye **gobierno** (cuotas, MCP allowlist, audit): sin eso, gVisor solo no hace el harness “suficiente”. Scorecard → `TODO_INVESTIGATIONS/04_kagent-dapr-kelos.md` (privado).

---

## 1. Contexto y motivación

### 1.1. El problema

Un agente que ejecuta código (modo A image-based de SANDBOX_PLAN, modo B script-based, o un agente de usuario que genera y ejecuta código) tiene **acceso al kernel del node** si corre como contenedor estándar. Si el agente es comprometido (RCE, prompt injection, código malicioso del admin), el blast radius incluye el host completo.

**Tres vectores de ataque típicos:**

1. **RCE en el script del agente** (caso 1, modo B): un `@mcp_tool` mal escrito abre un socket raw, lee `/proc/<pid>/environ` del host, exfiltra secrets.
2. **Imagen con CVEs** (caso 2, modo A): el admin trae `image: custom-sandbox:1.0` con `glibc 2.31` vulnerable. Un exploit escala a host.
3. **Prompt injection que lleva a exec de código** (caso 3, futuro): el LLM decide generar Python y ejecutarlo para "resolver el problema", sin que el admin lo autorizara.

**Defense in depth:** el video KubeCon Broadcom recomienda "containment" como capa adicional a NetworkPolicy y RBAC. **gVisor/Kata/Firecracker son esa capa.**

### 1.2. Lo que GratiaMesh tiene hoy (2026-07)

- **`SANDBOX_PLAN.md` §13.3 V1:** seccomp profile + chroot-like en Go. **Suficiente para el 80% de los deployments** (OSS, PYME, educación, ONG). Sin dependencias K8s. Funciona en `make dev`.
- **`SANDBOX_PLAN.md` §13.6 Patrón 3:** YAML de `runtimeClassName: gvisor` con nota "V2 enterprise". Solo la referencia rápida.
- **`TODO.md`:** entrada de investigación con tabla comparativa y 3 casos de uso.

**Lo que falta:** el plan detallado. Este doc lo es.

### 1.3. Coherencia con el dogma de GratiaMesh

`PRODUCT_STRATEGY.md` §2 principios: **"profundidad > amplitud"**, **"gobierno antes que autonomía"**. Runtime sandboxing es **gobierno a nivel de kernel**: el agente tiene autonomía funcional (puede hacer lo que el script dice), pero aislamiento físico (no toca el kernel del host). Es coherente con el dogma, no lo contradice.

`OPEN_SOURCE_STRATEGY.md` §3 capa L6 (Gobernanza) menciona "OIDC/SAML (Keycloak), multi-tenant, motor OWL/SHACL, informes ENS". Runtime sandboxing es **prerrequisito** para los multi-tenant y ENS — sin él, el resto es teoría.

---

## 2. Estado del arte: comparativa detallada

### 2.1. gVisor

**Qué es:** kernel intercept user-space. El proceso del agente cree que llama syscalls al kernel; en realidad, gVisor intercepta y reimplementa ~70% de los syscalls en user-space. El kernel real del node **nunca se toca** desde el contenedor.

**Madurez:** CNCF Graduated (2022). Mantenido por Google. Usado en producción por Google Cloud Run, AWS Fargate (opcional), Azure Container Instances.

**Overhead medido (papers de Google, no benchmarks propios):**
- CPU-intensive workloads (Python/Node): **10-15%** latency overhead.
- I/O-intensive (Python pandas, Go HTTP): **15-25%** overhead.
- Memory: **+50-100MB** por pod (el binario `runsc`).
- Network: **5-10%** throughput loss.

**Setup K8s:**
```bash
# 1. Instalar gVisor en cada node
yum install gvisor

# 2. Crear RuntimeClass
cat <<EOF | kubectl apply -f -
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: gvisor
handler: runsc
EOF

# 3. Los pods lo usan via spec.runtimeClassName: gvisor
```

**Limitaciones conocidas:**
- No soporta todos los syscalls (70% de Linux). Si un script usa io_uring, NFS, o cosas exóticas, falla.
- Memory overhead alto en deployments pequeños (poco beneficio para <512MB RAM).
- **No es magic** — un proceso que escape de gVisor toca el kernel real. Es defense in depth, no bala de plata.

### 2.2. Kata Containers

**Qué es:** microVM. Cada Pod corre en una VM ligera (QEMU o Cloud Hypervisor) con su propio kernel. Aislamiento a nivel de hypervisor.

**Madurez:** CNCF Graduated. Mantenido por OpenInfra Foundation. Usado por Alibaba, AWS Firecracker (compatible), Baidu.

**Overhead medido:**
- Boot time: **~125ms** (vs ~1ms de containerd normal).
- Memory: **+30-50MB** por pod (más liviano que gVisor).
- CPU: **5-10%** overhead (ligeramente mejor que gVisor en compute-bound).
- Network: similar a gVisor.

**Setup K8s:**
```bash
# 1. Kata runtime debe estar instalado como CRI plugin
# (más complejo que gVisor — requiere reconfigurar containerd/CRI-O)

# 2. RuntimeClass
cat <<EOF | kubectl apply -f -
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: kata
handler: kata
overlay: true   # para networking optimizado
EOF
```

**Limitaciones:**
- Boot time de 125ms importa si haces scale-to-zero cada request (gVisor es más rápido para esto).
- Requiere `/dev/kvm` en los nodes (nested virtualization o KVM habilitado).
- Setup más complejo que gVisor.

**Cuándo gana sobre gVisor:** multi-tenant con datos muy sensibles, donde el syscall filtering de gVisor no es suficiente (quieres kernel-level isolation real).

### 2.3. Firecracker

**Qué es:** microVM de AWS, optimizado para serverless. Cada microVM tiene su propio kernel, pero con un device model mínimo.

**Madurez:** CNCF Incubating. Usado por AWS Lambda y AWS Fargate.

**Overhead medido:**
- Boot time: **~125ms** (igual que Kata).
- Memory: **<5MB** por microVM (el más liviano de los 3).
- CPU: **<5%** overhead (el más bajo).
- Network: similar.

**Limitaciones:**
- AWS-centric. El soporte fuera de AWS es limitado pero existe (firecracker-containerd en Linux genérico).
- Device model mínimo: no soporta GPU passthrough, no soporta muchos devices.

**Cuándo gana:** serverless-style con scale-to-zero agresivo y cold start <200ms. Si tu caso es "el agente se invoca 1 vez al día", Firecracker es el indicado.

### 2.4. runsc (gVisor standalone)

**Qué es:** el binario `runsc` de gVisor, pero **sin K8s**. Útil para `make dev` o deployments en VMs/bare-metal.

**Cuándo se usa:** cuando quieres las garantías de gVisor pero no tienes cluster K8s (deployment monolito en un VPS, por ejemplo).

### 2.5. ~~Sysbox~~ (deprecado)

**Sysbox fue una alternativa a gVisor (container runtime con namespace enhancement).** Fue descontinuado en 2024. **NO usar.**

---

## 3. Matriz caso-de-uso × tecnología recomendada

| Caso de uso | SANDBOX_PLAN | Tecnología recomendada | Por qué |
|---|---|---|---|
| **Caso 1: MCP script del admin** (modo B) | `gratia.sandboxes` con `source_type='script'` | **gVisor** | Riesgo medium. Admin es trusted pero código puede tener bugs. gVisor intercepta syscalls peligrosos. Suficiente. |
| **Caso 2: Image-based custom** (modo A) | `gratia.sandboxes` con `source_type='image'` | **Kata Containers** o **gVisor** (según tenant) | Riesgo alto. Imagen puede tener CVEs. Kata da kernel isolation real. gVisor es fallback aceptable. |
| **Caso 3: Agente de usuario ejecutando código no-trusted** (futuro P3) | N/A todavía (no hay feature) | **Firecracker + read-only FS** (mandatory) | Riesgo crítico. El usuario final puede inyectar código malicioso. MicroVM + filesystem inmutable. |
| **Caso 4: Workflow interno (no user-supplied)** | Modo image-based con imagen del proyecto | **Seccomp + chroot** (V1 SANDBOX_PLAN) | Riesgo bajo. El código es del proyecto, no del admin. Suficiente. |

**Default por perfil de deployment:**

| Perfil | Default | Opt-in |
|---|---|---|
| `register-only` (OSS) | Seccomp + chroot | — |
| `operator-k8s` (enterprise) | gVisor | Kata por tenant high-trust |
| `multi-tenant SaaS` (futuro) | Kata | Firecracker para scale-to-zero agresivo |

---

## 4. Plan de rollout por perfil

### 4.1. `register-only` (OSS default — `make dev`, single VPS, educación)

**No se añade nada nuevo.** El admin aplica manualmente:

```bash
# Si quiere gVisor en su node
yum install gvisor
cat <<EOF | kubectl apply -f -
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: gvisor
handler: runsc
EOF
```

Y en su `manifest.yaml` del sandbox:
```yaml
spec:
  runtime:
    image: ...
    runtime_class_name: gvisor   # opt-in
```

El operator de SANDBOX_PLAN §6 acepta `runtime_class_name` como campo opcional del manifest. **No hay cambio en el código de GratiaMesh.**

**Detonante para implementar gVisor como default en este perfil:** ninguno previsto. Seccomp+chroot es suficiente.

### 4.2. `operator-k8s` (enterprise)

**Cambio en GratiaMesh:**

1. **Config nueva en `app_settings` o `federation_topology`:** `default_runtime_class: 'gvisor'`.
2. **Operator genera Pod spec con `runtimeClassName: gvisor` por defecto** para todos los sandbox pods.
3. **Override por sandbox:** el manifest puede especificar otro runtime (Kata, runsc).
4. **Métrica Prometheus nueva:** `sandbox_pod_runtime_class{class="gvisor|kata|runsc"}` (counter, cuántos pods corriendo por runtime).

**Effort:** ~200 LOC (operator config + generation + metric). 1 sprint.

### 4.3. `multi-tenant SaaS` (futuro P3)

**Cambio en GratiaMesh:**

1. **Por tenant** (no global): cada tenant tiene `tenant.runtime_class: 'kata' | 'firecracker'`.
2. **Operator genera el runtime correcto** según el tenant.
3. **Billing diferenciado** (si aplica): Kata consume más recursos, puede cobrarse premium.
4. **Setup de K8s cluster** con Kata/Firecracker instalado (responsabilidad del operador del cluster, no de GratiaMesh).

**Detonante:** SaaS multi-tenant real con clientes pagando. P3.

---

## 5. Integración con el operator de SANDBOX

### 5.1. Schema del manifest extendido

```yaml
apiVersion: gratia.dev/v1
kind: Sandbox
metadata:
  name: my-sandbox
spec:
  runtime:
    image: my-image:1.0.0
    port: 8080
    runtime_class: gvisor   # NUEVO: gvisor | kata | firecracker | runsc | (default = seccomp+chroot del V1)
    runtime_overhead_ms: 50   # esperado; el operator avisa si p95 > 2x
  # ... resto
```

### 5.2. Operator genera el Pod spec

```go
// internal/sandbox/operator/k8s.go
func (o *Operator) buildPodSpec(sandbox *Sandbox) corev1.Pod {
    runtimeClass := sandbox.Spec.Runtime.RuntimeClass
    if runtimeClass == "" {
        runtimeClass = o.defaultRuntimeClass  // from app_settings
    }
    
    return corev1.Pod{
        Spec: corev1.PodSpec{
            RuntimeClassName: ptr.String(runtimeClass),  // nil = default containerd
            // ... resto
            Containers: []corev1.Container{
                {
                    Name: "sandbox",
                    Image: sandbox.Spec.Runtime.Image,
                    SecurityContext: &corev1.SecurityContext{
                        RunAsNonRoot: ptr.Bool(true),
                        ReadOnlyRootFilesystem: ptr.Bool(true),
                        AllowPrivilegeEscalation: ptr.Bool(false),
                        Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
                    },
                },
            },
        },
    }
}
```

### 5.3. Validación al deploy

El operator chequea que el `runtimeClassName` declarado exista en el cluster:

```go
func (o *Operator) validateRuntimeClass(name string) error {
    if name == "" { return nil }  // default OK
    
    runtimeClasses, _ := o.kubeClient.NodeV1().RuntimeClasses().List(...)
    for _, rc := range runtimeClasses.Items {
        if rc.Name == name { return nil }
    }
    return fmt.Errorf("RuntimeClass %q not found in cluster; available: %v", name, availableNames(runtimeClasses))
}
```

Si el admin declara `kata` pero el cluster no lo tiene instalado, el deploy falla con error claro.

---

## 6. Benchmarks pendientes (no medidos aún)

> Estos benchmarks NO se han hecho en el proyecto. Se documentan aquí como trabajo futuro.

### 6.1. Overhead de gVisor vs containerd normal

**Workload propuesto:**
- Python con pandas leyendo 1GB CSV (CPU + memory bound)
- Go HTTP server respondiendo 10K req/s (network + CPU bound)
- Node.js chat agent típico (latency bajo)

**Métricas a medir:**
- p50, p95, p99 latency (ms)
- CPU usage (% del pod)
- Memory RSS (MB)
- Network throughput (req/s)

**Setup:**
- Cluster K8s kind con 3 nodes
- Mismo workload, mismo Pod spec, cambiando solo `runtimeClassName`
- 1000 requests, promedio de 3 runs

**Criterio de éxito:** overhead p95 < 30% (gVisor) vs containerd. Si es >50%, gVisor no es viable para SANDBOX interactivo (modo B).

### 6.2. Cold start de Kata vs gVisor

- Tiempo de "kubectl apply" → "pod ready" con `runtimeClassName: kata` vs `gvisor`.
- Importante para SANDBOX modo B con scale-to-zero.

### 6.3. Memory overhead por pod

- Containerd normal: ~10MB por pod idle.
- gVisor: ~80MB por pod idle (runsc + intercept).
- Kata: ~50MB por microVM idle.
- Firecracker: <5MB por microVM idle.

**Implicación:** si tienes 100 sandbox pods en un node, gVisor consume 8GB de overhead solo por runtime. **Importante para dimensionar nodes.**

---

## 7. Riesgos y mitigaciones

| Riesgo | Mitigación |
|---|---|
| **gVisor no soporta un syscall** que el script del admin necesita | El operator captura el error en runtime y devuelve 4xx con mensaje claro al agente. El admin puede cambiar a Kata o reportar el gap. |
| **Overhead del 15-20% rompe SLA de latencia** del LLM | Benchmarks pre-implementación (sección 6). Si p95 > 30% overhead, **no** se activa gVisor por defecto. |
| **Kata/Firecracker requieren K8s modificado** (no funciona en todos los clusters) | El operator valida el RuntimeClass al deploy. Si no existe, error claro. El admin decide: instalar runtime, usar otro, o quedarse con gVisor. |
| **Sysbox confusion** (deprecated pero aún en docs viejos) | Documentar claramente: "Sysbox está deprecated desde 2024, NO usar". |
| **gVisor memory overhead** (8GB para 100 pods) | Métrica `sandbox_pod_runtime_class` permite ver el coste. Capacity planning del cluster debe tenerlo en cuenta. |
| **Compliance audit pide "isolation a nivel de kernel"** | Kata/Firecracker son la respuesta. Documentar en `COMPLIANCE_DOCUMENTATION.md`. |

---

## 8. Plan de implementación (orden recomendado)

### 8.1. FASE 0 — Investigación profunda (~1-2 días, 0 LOC)

- [ ] Leer documentación oficial de gVisor, Kata, Firecracker.
- [ ] Investigar si hay benchmarks públicos de overhead con Python/Node/Go workloads similares a los de GratiaMesh.
- [ ] Verificar el estado actual de Sysbox (confirmar deprecated).
- [ ] Documentar conclusiones en este `RUNTIME_SANDBOXING_PLAN.md`.

**Criterio de éxito:** saber si gVisor overhead es aceptable para SANDBOX modo B (interactivo) o no.

### 8.2. FASE 1 — Setup en dev (~1 sprint, ~200 LOC)

- [ ] `SANDBOX_PLAN.md` §3.1 (manifest): añadir campo `runtime_class: optional`.
- [ ] `internal/sandbox/operator/k8s.go`: leer `runtime_class` del manifest, pasarlo al Pod spec.
- [ ] `internal/sandbox/operator/`: añadir `validateRuntimeClass()` (sección 5.3).
- [ ] Métrica Prometheus: `sandbox_pod_runtime_class{class="..."}` (counter).
- [ ] `docs/OPERATIONS.md`: documentar cómo instalar gVisor en un cluster dev.

**Criterio de éxito:** el admin puede declarar `runtime_class: gvisor` en un sandbox, el operator genera el Pod spec correcto, el cluster lo acepta.

### 8.3. FASE 2 — Default gVisor en enterprise (~1 sprint, ~300 LOC)

- [ ] `app_settings.default_runtime_class: 'gvisor'` (config global).
- [ ] Operator: si el manifest no declara `runtime_class`, usar el default de `app_settings`.
- [ ] UI: `/admin/sandboxes` muestra el runtime_class de cada sandbox.
- [ ] UI: `/admin/app_settings` permite cambiar el default.
- [ ] Documentar en `COMPLIANCE_DOCUMENTATION.md` cómo gVisor cumple requisitos de "kernel-level isolation".

**Criterio de éxito:** un cliente enterprise puede activar gVisor globalmente con 1 toggle en la UI.

### 8.4. FASE 3 — Kata/Firecracker (futuro P3)

- Solo si hay SaaS multi-tenant con clientes pagando por aislamiento fuerte.
- ~500 LOC + setup de cluster con Kata/Firecracker instalado.
- **No implementar hasta detonante explícito.**

---

## 9. Decisiones cerradas (consolidado)

### 9.1. Decisiones arquitectónicas (de este plan)

| # | Decisión | Resolución |
|---|---|---|
| 1 | Default por perfil de deployment | `register-only`: seccomp+chroot. `operator-k8s`: gVisor. `multi-tenant SaaS`: Kata o Firecracker. |
| 2 | ¿Sysbox? | NO. Deprecated 2024. |
| 3 | ¿Dónde vive `runtime_class`? | En el manifest del sandbox (opcional). Override del `app_settings.default_runtime_class` (global). |
| 4 | ¿Kata o gVisor para enterprise? | gVisor por default. Kata opt-in por tenant. |
| 5 | ¿Benchmarks antes de implementar? | Sí. FASE 0. Si overhead p95 >30%, no activar por defecto. |
| 6 | ¿Multi-tenant con Kata/Firecracker? | P3 futuro. No implementar hasta SaaS real. |
| 7 | ¿Adoptar agent-substrate para density? | **No en core.** Densidad local = `SANDBOX_PLAN` §6 (KEDA/pre-warm). Substrate/kagent = perfil opt-in solo con detonante (NN 04 scorecard 2026-08-11). |
| 8 | ¿Sandbox sin FinOps/MCP gate es “done”? | **No.** Isolation es capa de runtime; gobierno es prerrequisito de producto (`PRODUCT_STRATEGY`). |

### 9.2. Decisiones de planes anteriores (referenciadas)

- `SANDBOX_PLAN.md` §13.3 V1 (seccomp + chroot) — se mantiene.
- `SANDBOX_PLAN.md` §13.6 Patrón 3 (gVisor YAML) — referencia rápida; este plan es el detalle.
- `TODO.md` "Sandbox runtime para agentes" — entrada de investigación; este plan es la implementación.

### 9.3. Decisiones del usuario (Fernando, 2026-07-02)

- **gVisor NO se deja solo en SANDBOX_PLAN como referencia rápida** — se documenta plan completo.
- **3 sitios dispersos son problemáticos** — este plan los unifica.
- **Plan autocontenido (~500 líneas)** — preferido a "TODO simple".
- **Aplicable a cualquier agente, no solo SANDBOX MCP** — alcance general.

---

## 10. Referencias cruzadas

- `SANDBOX_PLAN.md` §13.3 (Runtime isolation V1)
- `SANDBOX_PLAN.md` §13.6 Patrón 3 (gVisor YAML)
- `TODO.md` "Sandbox runtime para agentes (gVisor, Kata, Firecracker)"
- `TODO_INVESTIGATIONS/04_kagent-dapr-kelos.md` — scorecard isolation vs density vs kagent/substrate
- `TODO_INVESTIGATIONS/18_sandbox-runtime-agents.md`
- `OPEN_SOURCE_STRATEGY.md` §3 capa L6 (Gobernanza)
- `COMPLIANCE_DOCUMENTATION.md` (cuando exista — compliance per layer)
- KubeCon 2026-07 video Broadcom (Rajesh Kakodkar, "AI agents + MCP servers on K8s 101")
- gVisor docs: https://gvisor.dev/
- Kata Containers: https://katacontainers.io/
- Firecracker: https://firecracker-microvm.github.io/

---

## 11. Veredicto (1 línea)

**gVisor es la opción por defecto para enterprise; Kata/Firecracker son P3 para multi-tenant. El plan de implementación es 3 fases: research (1-2 días), setup en dev (1 sprint, 200 LOC), default en enterprise (1 sprint, 300 LOC). Seccomp+chroot sigue siendo V1 para OSS. Sysbox está deprecated y NO se usa.**
