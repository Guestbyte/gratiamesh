# Agente documental y herramientas del sistema para Data Products

## Resumen
Las herramientas de creación y evolución de tablas estructuradas (Data Products tabulares en Postgres) son **herramientas del sistema** normales del catálogo (`gratia.tools`, `tool_type: "platform"`, grupo `gratia-platform-write`). Se pueden asignar a cualquier agente (por ejemplo el agente **Personal**) y quedan disponibles automáticamente para el asistente de Gratia (`gratia-assistant`).

No hace falta activar ningún flag especial en `context_policy` para habilitarlas: basta con asignar las herramientas al agente. Opcionalmente se pueden ajustar los topes (`max_data_products`, por defecto 25, y `max_columns`, por defecto 30) en `context_policy.autonomous_catalog`.

## Herramientas del sistema
- `create_data_product` (`catalog.dp.create`): crea una tabla tabular certificada en `gratia_records`, la vincula al agente y concede permiso de escritura únicamente al usuario que la pidió. **Siempre exige confirmación explícita del usuario en el chat** (HITL obligatorio), independientemente de la política `tool_hitl` del agente.
- `extend_data_product` (`catalog.dp.extend`): añade columnas nuevas a cualquier Data Product tabular donde el usuario tenga permiso de escritura.
- `alter_data_product_column` (`catalog.dp.alter_column`): renombra una columna, cambia su tipo (validando antes dentro de una transacción que todos los valores existentes se convierten sin pérdida de datos) o actualiza su descripción / obligatoriedad.
- `delete_data_product_column` (`catalog.dp.delete_column`): elimina una columna de la tabla y del `attribute_schema`. **Acción peligrosa con confirmación obligatoria (HITL)**; impide borrar columnas del sistema o dejar la tabla sin columnas.

Las herramientas de registros (`list_records`, `get_record`, `aggregate_records`, `upsert_record`, `delete_record`) y catálogo (`list_certified_objects`, `lookup_definition`) se habilitan automáticamente cuando un agente tiene asignada alguna de estas herramientas, aunque empiece con 0 Data Products. `delete_record` también requiere confirmación obligatoria (HITL).

## Archivado durable en Mis Documentos
Al guardar una fila con `upsert_record` pasando `attachment_id` (o `archive_attachment: true`), Gratia archiva el adjunto original (foto o PDF) en **Mis Documentos** del usuario (S3 bajo el prefijo `userdocs/<user_id>/<doc_id>/<filename>`, fila en `gratia.knowledges` con `owner_user_id`):
- El archivo persiste aunque se borre la conversación.
- No se duplica si se vuelve a guardar el mismo `attachment_id`.
- La fila queda enlazada vía `document_id` y la respuesta devuelve `preview_url` (`/api/v1/chat/my-documents/{id}/file`) y `download_url` (`...?download=1`).
- Tanto la página **Mis Documentos** (`/admin/product/my-documents`) como la app de chat (`/app`) ofrecen vista previa inline de imágenes y PDFs y descarga directa.

## Flujo conversacional y progreso
Estas herramientas son totalmente compatibles con `context_policy.progress_narration` (`mode: "conversational"`, `style: "chat_bubbles"`): el agente narra en lenguaje natural lo que va comprobando antes de cada ronda de herramientas y se detiene limpiamente en la tarjeta de confirmación cuando va a crear un almacén nuevo o borrar una columna/fila.
