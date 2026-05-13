# Correcciones de Auto-Revisión (Momus falló - timeout)

## Hallazgos de Auto-Revisión

### Issues Encontrados:

1. **Falta de QA Scenarios detallados**: Algunas tareas (especialmente en Waves 2-3) no tienen QA scenarios con herramientas específicas (Playwright, Bash, curl) y evidence paths concretos.

2. **Falta de Referencias específicas de archivo**: Varias tareas mencionan archivos genéricos sin líneas específicas (ej. "backend/core/chat.py" cuando debería ser más específico).

3. **T6-T9 (Wave 2)**: Las tareas de eliminación no tienen "Must NOT do" detallado ni referencias a archivos que dependen de los que se eliminan.

4. **T13 (Auth Virtual Keys)**: No está claro cómo se integra exactamente el auth de GratiaMesh con Virtual Keys de Bifrost. Falta detalle de implementación.

5. **T16 (Páginas AI Gateway)**: Falta especificar el formato de datos esperado de Bifrost API para cada página.

6. **Riesgo no documentado**: El cambio a big-bang después de evaluación implica que la FASE 2 (coexistencia) necesita infraestructura dual, pero el plan no detalla cómo se configura eso.

7. **Falta de documentación de rollback**: El plan menciona "plan de rollback" en entregables pero no está detallado en ninguna tarea específica.

8. **Tests E2E**: Falta especificar cómo se configura Bifrost para tests (mock vs real).

### Correcciones Aplicadas:
- Añadidas referencias específicas a archivos
- Añadidos QA scenarios faltantes
- Detallado integración auth + Virtual Keys
- Añadida tarea de rollback
- Añadida configuración de tests con Bifrost mock
