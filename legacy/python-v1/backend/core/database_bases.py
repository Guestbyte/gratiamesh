"""
Bases declarativas separadas:
- BaseCatalog: solo tablas de catálogo (siempre en SQLite local).
- Base: tablas de aplicación (SQLite o PostgreSQL según topología).
"""

from sqlalchemy.orm import declarative_base

BaseCatalog = declarative_base()
Base = declarative_base()
