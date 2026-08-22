def execute(input: dict) -> dict:
    import re
    import urllib.error
    import urllib.request
    import xml.etree.ElementTree as ET

    RSS_BASE = "https://eventos.murcia.es/rss/events/es.rss"
    RSS_CATEGORY = "https://eventos.murcia.es/rss/category/{category_id}/es.rss"
    CATEGORIES = {
        "arte": "95-116",
        "cine": "95-68",
        "concierto": "95-139",
        "cultura": "95-179",
        "danza": "95-144",
        "deportes": "95-27",
        "exposicion": "95-141",
        "festivales": "95-20",
        "gastronomia": "95-100",
        "infantil": "95-57",
        "musica": "95-61",
        "teatro": "95-63",
        "turismo": "95-26",
    }

    category = input.get("category")
    limit = input.get("limit", 10)
    rss_limit = input.get("rss_limit", 30)
    try:
        limit = int(limit)
        rss_limit = int(rss_limit)
    except (TypeError, ValueError):
        return {"ok": False, "error": "limit and rss_limit must be integers"}

    if limit < 1 or limit > 50:
        return {"ok": False, "error": "limit must be between 1 and 50"}
    if rss_limit < 1 or rss_limit > 100:
        return {"ok": False, "error": "rss_limit must be between 1 and 100"}

    url = RSS_BASE
    if category is not None and str(category).strip():
        if not isinstance(category, str):
            return {"ok": False, "error": "category must be a string"}
        cat_key = category.lower().strip()
        cat_id = CATEGORIES.get(cat_key)
        if not cat_id:
            keys = ", ".join(sorted(CATEGORIES))
            return {"ok": False, "error": f"unknown category {category!r}; valid: {keys}"}
        url = RSS_CATEGORY.format(category_id=cat_id)

    req = urllib.request.Request(
        url,
        headers={
            "User-Agent": "gratiamesh-mcp-murcia/1.0",
            "Accept": "application/rss+xml, application/xml, text/xml, */*",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            xml_text = resp.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return {"ok": False, "error": f"HTTP {e.code}"}
    except Exception as e:
        return {"ok": False, "error": str(e)}

    try:
        root = ET.fromstring(xml_text)
    except ET.ParseError as e:
        return {"ok": False, "error": f"RSS parse error: {e}"}

    channel = root.find("channel")
    if channel is None:
        return {"ok": False, "error": "invalid RSS: missing channel"}

    def strip_html(html: str) -> str:
        if not html:
            return ""
        text = re.sub(r"<[^>]+>", " ", html)
        return re.sub(r"\s+", " ", text).strip()

    def extract_location(desc_html: str) -> str:
        if not desc_html:
            return ""
        match = re.search(r"<p[^>]*>(.*?)</p>", desc_html, re.I | re.S)
        if match:
            return strip_html(match.group(1))
        return strip_html(desc_html)[:160]

    def event_id_from_link(link: str) -> str:
        if not link:
            return ""
        if "@" in link:
            return link.split("@")[-1].replace(".html", "")
        if "/event_detail/" in link:
            return link.split("/event_detail/")[-1].replace(".html", "")
        return ""

    scanned = []
    for item in channel.findall("item"):
        if rss_limit > 0 and len(scanned) >= rss_limit:
            break
        title_el = item.find("title")
        link_el = item.find("link")
        pub_el = item.find("pubDate")
        desc_el = item.find("description")
        title = (title_el.text or "").strip() if title_el is not None else ""
        link = (link_el.text or "").strip() if link_el is not None else ""
        pub_date = (pub_el.text or "").strip() if pub_el is not None else ""
        desc = desc_el.text if desc_el is not None and desc_el.text else ""
        scanned.append(
            {
                "title": title,
                "link": link,
                "pub_date": pub_date,
                "event_id": event_id_from_link(link),
                "location": extract_location(desc),
            }
        )

    return {
        "ok": True,
        "data": {
            "rss_url": url,
            "category": category or "todas",
            "total_scanned": len(scanned),
            "events": scanned[:limit],
        },
    }
