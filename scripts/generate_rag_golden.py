#!/usr/bin/env python3
"""Generate the rag-faq-es golden pack: short ES docs with unique facts.

Each document holds a handful of answerable facts used later for manual
precision@k checks. All content is synthetic (Acme Corp).
"""
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
PACK = ROOT / "fixtures" / "golden" / "rag-faq-es"

DOCS: dict[str, str] = {}


def md(title: str, body: list[str]) -> str:
    return "# " + title + "\n\n" + "\n\n".join(body) + "\n"


def main() -> None:
    PACK.mkdir(parents=True, exist_ok=True)
    files = {
        "vacaciones.md": md("Política de vacaciones", [
            "Cada empleado de Acme Corp dispone de 25 días naturales de vacaciones por año completo.",
            "Los periodos mínimos son de 5 días y no se acumulan más de 10 días al año siguiente.",
            "Las solicitudes se envían a Recursos Humanos con 15 días de antelación.",
        ]),
        "teletrabajo.md": md("Política de teletrabajo", [
            "Acme permite hasta 3 días de teletrabajo por semana por persona.",
            "El teletrabajo requiere aprobación del responsable directo.",
            "El equipo de soporte no puede teletrabajar los lunes.",
        ]),
        "seguridad.md": md("Normas de seguridad interna", [
            "Toda credencial se rota cada 90 días.",
            "El acceso a producción requiere doble autenticación.",
            "Los portátiles usan cifrado de disco obligatorio.",
        ]),
        "catering.md": md("Catering y eventos", [
            "El catering interno entrega el menú semanal los viernes.",
            "El aforo de la sala de eventos es de 40 personas.",
            "El presupuesto de coffee break por evento es de 120 euros.",
        ]),
        "vehiculos.md": md("Vehículos de empresa", [
            "La flota de empresa incluye 12 furgonetas y 5 coches eléctricos.",
            "El seguro de flota se renueva cada mes de junio.",
            "Las furgonetas se reservan a través de la app interna.",
        ]),
        "prensa.md": md("Guía de prensa", [
            "Los comunicados de prensa los aprueba el equipo de comunicación.",
            "No se comparten cifras financieras sin autorización del CFO.",
            "El portavoz oficial es la directora de comunicación, Ana Costa.",
        ]),
        "pf.vacaciones": None,  # placeholder cleared below
    }

    # Build the two contrasting contracts for desambiguation.
    files["contrato-laboral.md"] = md("Contrato laboral tipo", [
        "El contrato laboral tipo de Acme es de duración indefinida con periodo de prueba de 6 meses.",
        "El salario bruto se revisa anualmente conforme al convenio colectivo.",
        "La jornada laboral es de 40 horas semanales en régimen presencial o híbrido.",
    ])
    files["contrato-cloud.md"] = md("Contrato de servicios cloud", [
        "El contrato cloud de Acme ofrece un SLA del 99,9% de disponibilidad mensual.",
        "La nube privada gestiona hasta 40 nodos y 5 terabytes de datos.",
        "Los servicios cloud se cobran por consumo con compromiso de 12 meses.",
    ])
    files.pop("pf.vacaciones", None)

    for name, content in files.items():
        (PACK / name).write_text(content, encoding="utf-8")
        print(f"  rag-faq-es/{name}")


if __name__ == "__main__":
    main()