#!/usr/bin/env python3
"""Generate synthetic golden dataset files for GratiaMesh extraction tests.

Writes .md/.txt/.csv/.json/.html directly (checked into git) and generates
binary formats (docx, xlsx, pptx, pdf, png, eml, legacy doc/rtf) under
fixtures/golden/<pack>/.

Usage: python3 scripts/generate_golden.py
Uses system-reportlab + user-site python-docx/openpyxl/pptx; runs under a
clean environment because the Cursor AppImage pollutes LD_LIBRARY_PATH.
"""
from __future__ import annotations

import os
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
GOLDEN = ROOT / "fixtures" / "golden"

# ---------------------------------------------------------------- helpers


def write_text(filename: str, content: str) -> Path:
    p = Path(filename)
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(content, encoding="utf-8")
    return p


# ---------------------------------------------------------------- office


def gen_docx(out: Path) -> None:
    import docx
    d = docx.Document()
    d.add_heading("Manual de onboarding — Acme Corp", level=1)
    d.add_paragraph(
        "Este manual describe el proceso de incorporación de nuevas personas "
        "a Acme Corp durante el primer mes."
    )
    d.add_heading("Fases del onboarding", level=2)
    d.add_paragraph(
        "Fase 1 — Documentación y accesos. El primer lunes se entregan las credenciales "
        "y se completa la formación de seguridad de 90 minutos."
    )
    d.add_paragraph(
        "Fase 2 — Formación técnica. Durante la segunda semana se cubren las herramientas "
        "internas y el flujo de despliegue."
    )
    d.add_paragraph(
        "Fase 3 — Primer proyecto. En el tercer mes se asigna un mentor y se entrega una "
        "tarea real para revisión."
    )
    d.add_heading("Política de teletrabajo", level=2)
    d.add_paragraph(
        "Acme permite hasta 3 días de teletrabajo por semana, sujeto a aprobación "
        "del responsable directo."
    )
    tbl = d.add_table(rows=2, cols=3)
    tbl.style = "Table Grid"
    for c, title in enumerate(("Fase", "Semana", "Responsable")):
        tbl.rows[0].cells[c].text = title
    tbl.rows[1].cells[0].text = "Documentación"
    tbl.rows[1].cells[1].text = "1"
    tbl.rows[1].cells[2].text = "RRHH"
    d.save(out)


def gen_xlsx(out: Path) -> None:
    import openpyxl
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Presupuesto Q1"
    ws.append(["Concepto", "Importe EUR", "Aprobado"])
    ws.append(["Salarios", 250000, True])
    ws.append(["Infraestructura", 42000, True])
    ws.append(["Marketing", 18000, False])
    ws.append(["Formación", 6000, True])
    ws2 = wb.create_sheet("Gastos por mes")
    ws2.append(["Mes", "Total EUR"])
    ws2.append(["enero", 104000])
    ws2.append(["febrero", 109500])
    ws2.append(["marzo", 107700])
    wb.save(out)


def gen_pptx(out: Path) -> None:
    from pptx import Presentation
    prs = Presentation()
    layout = prs.slide_layouts[1]
    s1 = prs.slides.add_slide(layout)
    s1.shapes.title.text = "Planificación 2026"
    s1.placeholders[1].text = "Objetivos trimestrales de Acme Corp."
    s2 = prs.slides.add_slide(layout)
    s2.shapes.title.text = "Prioridades Q1"
    s2.placeholders[1].text = (
        "1) Estabilidad del producto · 2) Contratación de 5 personas · 3) Lanzamiento del paquete Pro"
    )
    prs.save(out)


# ---------------------------------------------------------------- pdf


def gen_pdf_digital(out: Path) -> None:
    from reportlab.lib.pagesizes import A4
    from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
    from reportlab.lib.units import cm
    from reportlab.platypus import Paragraph, SimpleDocTemplate, Spacer

    styles = getSampleStyleSheet()
    doc = SimpleDocTemplate(str(out), pagesize=A4)
    story = [
        Paragraph("Informe de ventas — T1 2026", styles["Title"]),
        Spacer(1, 0.4 * cm),
        Paragraph(
            "Este informe resume las ventas consolidadas de Acme Corp en el primer "
            "trimestre de 2026. El GMV pagado (metric_gmv_paid_q1) asciende a "
            "15.419,32 euros según pedidos con status=paid.",
            styles["BodyText"],
        ),
        Spacer(1, 0.3 * cm),
        Paragraph(
            "Clientes con más peso: Marta Ruiz (C-003) en licencias y Ana Torres "
            "(C-001) en mix hardware/licencias. El pedido 2093 a Nova Consulting "
            "(C-005) queda committed por 3.659,85 EUR con entrega el 30 de abril.",
            styles["BodyText"],
        ),
        Spacer(1, 0.3 * cm),
        Paragraph(
            "Se recomienda mantener la inversión en soporte y reforzar el equipo de "
            "customer success antes del próximo ejercicio.",
            styles["BodyText"],
        ),
    ]
    doc.build(story)


def gen_pdf_poor(out: Path) -> None:
    """Synthetic 'scanned-like' PDF: text drawn as large glyphs without a real
    text layer. Heuristic: pdfcpu/Chunk after CleanText yields <150 useful chars,
    triggering the auto cascade (D22). Some extractors may still read glyphs."""
    from reportlab.pdfbase.pdfmetrics import stringWidth
    from reportlab.pdfgen import canvas
    c = canvas.Canvas(str(out), pagesize=(595, 842))
    c.setFont("Helvetica", 16)
    lines = [
        "FACTURA     2026-0221",
        "CLIENTE   NOVA CONSULTING",
        "IMPORTE    1.250,00 EUR",
        "VENCIMIENTO   30 ABR 2026",
        "REF   REF000221",
    ]
    y = 760
    for line in lines:
        c.drawString(60, y, line)
        y -= 40
    c.save()


# ---------------------------------------------------------------- image


def gen_png_table(out: Path) -> None:
    from PIL import Image, ImageDraw, ImageFont
    try:
        font = ImageFont.truetype("DejaVuSans", 28)
    except Exception:
        font = ImageFont.load_default()
    img = Image.new("RGB", (800, 520), "white")
    d = ImageDraw.Draw(img)
    d.text((40, 40), "Precios Acme 2026", fill="black", font=font)
    rows = [
        ("Plan", "Precio"),
        ("Starter", "0 EUR"),
        ("Pro", "24 EUR/mes"),
        ("Enterprise", "a medida"),
    ]
    yy = 130
    for left, right in rows:
        d.text((40, yy), left, fill="black", font=font)
        d.text((420, yy), right, fill="black", font=font)
        yy += 70
    foto = "table"
    img.save(out)


def gen_png_notice(out: Path) -> None:
    from PIL import Image, ImageDraw, ImageFont
    try:
        font = ImageFont.truetype("DejaVuSans", 26)
    except Exception:
        font = ImageFont.load_default()
    img = Image.new("RGB", (700, 300), "#fff8e1")
    d = ImageDraw.Draw(img)
    d.text((40, 60), "AVISO: mantenimiento programado", fill=(0, 0, 0), font=font)
    d.text((40, 130), "Sábado 14:00 - 16:00 UTC", fill="black", font=font)
    d.text((40, 200), "Contacto: ops@acme.example", fill="black", font=font)
    img.save(out)


# ---------------------------------------------------------------- legacy


def gen_eml(out: Path) -> None:
    content = (
        "MIME-Version: 1.0\r\n"
        "Date: Mon, 09 Mar 2026 10:00:00 +0000\r\n"
        "From: ventas@acme.example\r\n"
        "To: gerencia@acme.example\r\n"
        "Subject: Renovación de contrato licencia Pro (LIC-202)\r\n"
        "Content-Type: text/plain; charset=utf-8\r\n"
        "\r\n"
        "Hola,\r\n\r\n"
        "Propuesta de renovación anual: 12 unidades de LIC-202 (Licencia Pro anual a 240 EUR)\r\n"
        "= 2.880 EUR para el próximo ejercicio.\r\n\r\n"
        "Clientes T1 con LIC-202 pagada: Ana Torres (C-001) y Marta Ruiz (C-003).\r\n\r\n"
        "Saludos,\r\nVentas\r\n"
    )
    write_text(out, content)


def gen_doc_rtf(out: Path) -> None:
    """Legacy Word 'document' stored as RTF (openable as .doc). Extraction goes
    to Tika; with Tika off it should be skipped under mode=auto."""
    rtf = (
        "{\\rtf1\\ansi\\deff0\n"
        "{\\fonttbl{\\f0\\fnil Times New Roman;}}\n"
        "\\f0\\fs28 Carta de compromiso\\par\n"
        "\\fs24\n"
        "Por la presente, Acme Corp se compromete a entregar el pedido "
        "2093 a Nova Consulting (C-005) antes del 30 de abril de 2026.\\par\n"
        "Total: 3.659,85 EUR (15x HW-1001 + 4x LIC-202 + 1x SRV-CONS).\\par\n"
        "}"
    )
    write_text(out, rtf)


# ---------------------------------------------------------------- build


def sync_mime_mixed() -> None:
    """mime-mixed = one file per family for a single auto collection smoke."""
    mapping = [
        ("extraction-text/politica-vacaciones.md", "mime-mixed/01-politica.md"),
        ("extraction-office/manual-onboarding.docx", "mime-mixed/02-manual.docx"),
        ("extraction-pdf/informe-ventas-t1.pdf", "mime-mixed/03-informe.pdf"),
        ("extraction-legacy/renovacion-licencia.eml", "mime-mixed/04-renovacion.eml"),
    ]
    for src, dst in mapping:
        sp = GOLDEN / src
        dp = GOLDEN / dst
        if sp.exists():
            dp.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(sp, dp)


def main() -> None:
    packs = {
        "extraction-office": {
            "manual-onboarding.docx": gen_docx,
            "presupuesto-q1.xlsx": gen_xlsx,
            "planificacion-2026.pptx": gen_pptx,
        },
        "extraction-pdf": {
            "informe-ventas-t1.pdf": gen_pdf_digital,
            "factura-escaneada-sintetica.pdf": gen_pdf_poor,
        },
        "extraction-image": {
            "precios-acme.png": gen_png_table,
            "aviso-mantenimiento.png": gen_png_notice,
        },
        "extraction-legacy": {
            "carta-compromiso.rtf": gen_doc_rtf,
            "renovacion-licencia.eml": gen_eml,
        },
    }
    for pack, files in packs.items():
        pdir = GOLDEN / pack
        pdir.mkdir(parents=True, exist_ok=True)
        for name, fn in files.items():
            out = pdir / name
            fn(out)
            print(f"  {pack}/{name} ({fn.__name__}) -> {out.stat().st_size} B")
    sync_mime_mixed()
    print("Done.")


if __name__ == "__main__":
    main()