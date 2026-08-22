def execute(input: dict) -> dict:
    import json
    import re
    import urllib.error
    import urllib.parse
    import urllib.request

    API_BASE = "https://dev.solucionbase.net/es/jsonapi/node/lugar"

    limit = input.get("limit", 10)
    search = input.get("search", "") or ""
    try:
        limit = int(limit)
    except (TypeError, ValueError):
        return {"ok": False, "error": "limit must be an integer"}
    if limit < 1 or limit > 30:
        return {"ok": False, "error": "limit must be between 1 and 30"}
    if not isinstance(search, str):
        return {"ok": False, "error": "search must be a string"}

    def strip_html(html):
        if not html:
            return ""
        text = re.sub(r"<[^>]+>", " ", html)
        return re.sub(r"\s+", " ", text).strip()

    def http_get_json(url, timeout=25):
        req = urllib.request.Request(
            url,
            headers={
                "Accept": "application/vnd.api+json",
                "User-Agent": "gratiamesh-mcp-murcia/1.0",
            },
        )
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def extract_image_url(node, included_files):
        rel = node.get("relationships", {}).get("field_imagen_principal", {}).get("data")
        if not rel:
            return None
        file_id = rel.get("id")
        for inc in included_files:
            if inc.get("id") == file_id and inc.get("type") == "file--file":
                url_path = inc.get("attributes", {}).get("uri", {}).get("url")
                if url_path:
                    return "https://dev.solucionbase.net" + url_path
        return None

    def parse_paragraphs(paragraphs_data):
        result = {
            "detailed_description": [],
            "history_culture": [],
            "contact_info": {},
            "schedules": None,
            "price": None,
        }
        for para in paragraphs_data:
            ptype = para.get("type")
            attrs = para.get("attributes", {})

            if ptype == "paragraph--titular_y_texto":
                text_html = (attrs.get("field_texto_titular") or {}).get("value")
                plain = strip_html(text_html or "")
                if plain:
                    result["detailed_description"].append(plain)

            elif ptype == "paragraph--contenido_combinado":
                text_html = (attrs.get("field_layout_texto") or {}).get("value")
                plain = strip_html(text_html or "")
                if plain:
                    result["detailed_description"].append(plain)
                    result["history_culture"].append(plain)

            elif ptype == "paragraph--bloque_info_contacto":
                contact = {}
                if (attrs.get("field_direccion_info") or "").strip():
                    contact["address"] = attrs["field_direccion_info"].strip()
                if attrs.get("field_telefono_info"):
                    contact["phone"] = attrs["field_telefono_info"]
                if attrs.get("field_email_principal_info"):
                    contact["email"] = attrs["field_email_principal_info"]
                web_link = attrs.get("field_enlace_informacion_web") or {}
                if web_link.get("uri"):
                    contact["official_link"] = web_link["uri"]
                if attrs.get("field_informacion_adicional"):
                    contact["additional_info"] = attrs["field_informacion_adicional"]
                result["contact_info"] = contact

            elif ptype == "paragraph--horario":
                text_html = (attrs.get("field_texto_horario") or {}).get("value")
                plain = strip_html(text_html or "")
                if plain:
                    result["schedules"] = plain

            elif ptype == "paragraph--tarifa":
                text_html = (attrs.get("field_texto_tarifa") or {}).get("value")
                plain = strip_html(text_html or "")
                if plain:
                    result["price"] = plain

        return result

    def fetch_paragraphs(node_id):
        url = API_BASE + "/" + urllib.parse.quote(node_id, safe="") + "/field_contenido_estructurado"
        try:
            data = http_get_json(url, timeout=20)
            return data.get("data", [])
        except Exception:
            return []

    query = urllib.parse.urlencode({"page[limit]": "50"})
    url = API_BASE + "?include=field_imagen_principal&" + query
    if search.strip():
        extra = urllib.parse.urlencode(
            {
                "filter[title][value]": search.strip(),
                "filter[title][operator]": "CONTAINS",
            }
        )
        url = url + "&" + extra

    nodes = []
    try:
        while url and len(nodes) < limit:
            data = http_get_json(url)
            included_files = data.get("included", [])
            for node in data.get("data", []):
                if len(nodes) >= limit:
                    break
                attr = node.get("attributes", {})
                nodes.append(
                    {
                        "id": node.get("id"),
                        "nid": attr.get("drupal_internal__nid"),
                        "title": attr.get("title"),
                        "short_description": attr.get("field_descripcion_corta"),
                        "image_url": extract_image_url(node, included_files),
                        "path_alias": (attr.get("path") or {}).get("alias"),
                    }
                )
            next_href = (data.get("links") or {}).get("next", {}).get("href")
            url = next_href if next_href and len(nodes) < limit else None
    except urllib.error.HTTPError as e:
        return {"ok": False, "error": "HTTP " + str(e.code)}
    except Exception as e:
        return {"ok": False, "error": str(e)}

    items = []
    for node in nodes:
        parsed = parse_paragraphs(fetch_paragraphs(node["id"]))
        contact = parsed.get("contact_info") or {}
        items.append(
            {
                "title": node.get("title"),
                "short_description": node.get("short_description"),
                "image_url": node.get("image_url"),
                "path_alias": node.get("path_alias"),
                "official_link": contact.get("official_link"),
                "address": contact.get("address"),
                "phone": contact.get("phone"),
                "email": contact.get("email"),
                "additional_info": contact.get("additional_info"),
                "schedules": parsed.get("schedules"),
                "price": parsed.get("price"),
                "detailed_description": "\n\n".join(parsed.get("detailed_description") or []),
                "history_culture": "\n\n".join(parsed.get("history_culture") or []),
            }
        )

    return {
        "ok": True,
        "data": {
            "search": search.strip() or None,
            "total": len(items),
            "items": items,
        },
    }
