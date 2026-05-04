# Estilo de formularios

El diseño de formularios (Suscripciones, API Explorer en Settings) está centralizado en **BaseLayout.astro**. Para replicar el mismo aspecto en nuevas páginas, usa estas clases CSS.

## Clases disponibles

| Clase | Uso |
|-------|-----|
| `form-label` | Etiqueta de campo (`<label>`) |
| `form-input` | Input texto, número, url |
| `form-input-checkbox` | Checkbox |
| `form-field` | Contenedor de un campo (label + input) |
| `btn-primary` | Botón principal (Mesh Teal — ver `src/lib/gratia-theme.css`) |
| `btn-secondary` | Botón secundario (borde) |
| `btn-danger` | Botón de eliminar (rojo) |
| `btn-sm` | Tamaño pequeño (combinar con btn-secondary/btn-danger) |
| `card` | Contenedor tipo tarjeta |
| `card-body` | Contenido con padding |
| `alert-error` | Mensaje de error |
| `form-param-group` | Grupo Path/Query/Body (fieldset) |
| `form-actions` | Contenedor de botones al final del formulario |

## Ejemplo

```html
<form>
  <div class="form-field">
    <label for="nombre" class="form-label">Nombre *</label>
    <input type="text" id="nombre" class="form-input" required />
  </div>
  <div class="form-actions">
    <button type="button" class="btn-secondary">Cancelar</button>
    <button type="submit" class="btn-primary">Guardar</button>
  </div>
</form>
```

En formularios generados por JavaScript (como el API Explorer embebido en Settings), asigna las mismas clases al crear los elementos: `label.className = "form-label"`, `input.className = "form-input"`, etc.
