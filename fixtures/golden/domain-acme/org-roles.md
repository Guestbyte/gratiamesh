# Acme Corp — organización y roles (dominio)

## Entidad: organización
- **Acme Corp** (CIF sintético B-00000000) vende hardware, licencias y servicios en EUR.
- Cost centers alineados con presupuesto Q1: Salarios, Infraestructura, Marketing, Formación.

## Personas (empleados) — detalle en `employees.csv`

| person_id | nombre | rol | email trabajo |
|-----------|--------|-----|---------------|
| E-010 | Ana Costa | Directora de comunicación | ana.costa@acme.example |
| E-020 | Carlos Fernández | CFO | cfo@acme.example |
| E-031 | Elena Vargas | Especialista RRHH | elena.vargas@acme.example |
| E-041 | Javier Soto | Account manager | javier.soto@acme.example |
| E-051 | Lucía Méndez | Agente soporte | lucia.mendez@acme.example |
| E-061 | Miguel Ortega | Ops lead | miguel.ortega@acme.example |

Equipos lógicos: E-030 RRHH (cola), E-040 Ventas (`ventas@acme.example`), E-050 Soporte, E-060 Ops (`ops@acme.example`).

## Relación empleado → política
- Empleados Acme gobernados por: vacaciones (25 días), teletrabajo (máx. 3 días/semana), seguridad (rotación credenciales 90 días).
- PII de empleados: ver `pii-inventory.md` · handling estricto (mask/block).
