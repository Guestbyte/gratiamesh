# Investigación diferida — telemetría de agentes externos

> **Estado:** no implementar ahora (2026-10-19).  
> **Decisión:** un agente que no corre en GratiaMesh no aporta ejecuciones fiables. Registrar “runs de fuera” solo tendría sentido con un emisor explícito (webhook, CSV o proxy). No es descubrimiento pasivo.

## Pregunta

¿Puede Gratia inventariar ejecuciones de agentes que viven en Copilot Studio, Bedrock, LangGraph u otro runtime?

## Hallazgo

No, salvo que ese runtime **envíe** los hechos o **pase** el tráfico por Gratia.

| Camino | Qué daría | Por qué no ahora |
|--------|-----------|------------------|
| Ficha `agent_type=external` | Documentar que el bot existe | Ya se puede crear; **no se ejecuta** (`ErrExternalAgent`) |
| Push de eventos | Actividad declarada, no verificada | Producto distinto (ingesta de telemetría) |
| Proxy / gateway | Uso real | Solo agentes que pasen por `/v1` |
| Escaneo de red o SaaS | Shadow Agents de toda la org | Fuera de perímetro de Gratia |

## Si se retoma

1. Confirmar un cliente que ya empuja eventos (no “descubrirlos”).
2. Tabla aparte de `agent_runs` (origen, id externo, tokens opcionales), sin ejecutar el grafo.
3. Panel Grafana de solo lectura sobre esa tabla.
4. No mezclar con HITL ni con el runtime nativo.

Complejidad estimada si se retoma: `M` / API de ingesta + vista / riesgo medio (datos no verificados).
