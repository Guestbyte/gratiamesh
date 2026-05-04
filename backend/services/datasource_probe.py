"""
Comprobación de conectividad y muestra ligera por tipo de datasource.

Diseño: funciones puras + dependencias opcionales con mensajes claros si falta un paquete.
No replica el conector monolítico de sofia-core; solo lo necesario para Light.
"""

from __future__ import annotations

import logging
from typing import Any
from urllib.parse import quote

from sqlalchemy import create_engine, text
from sqlalchemy.engine import URL

logger = logging.getLogger(__name__)


def _ok(
    sample: dict[str, Any] | None = None,
) -> tuple[bool, str | None, dict[str, Any] | None]:
    return True, None, sample or {}


def _fail(msg: str) -> tuple[bool, str | None, dict[str, Any] | None]:
    return False, msg, None


def build_sqlalchemy_url(cfg: dict[str, Any]) -> URL:
    dialect = (cfg.get("database_dialect") or "").strip().lower()
    driver = (cfg.get("database_driver") or "").strip() or None
    database = cfg.get("database_path")
    user = cfg.get("username") or ""
    password = cfg.get("password") or ""
    host = cfg.get("host")
    port = cfg.get("port")

    if dialect in ("postgresql", "postgres", "psycopg2"):
        if None in (host, port, database):
            raise ValueError("PostgreSQL requires host, port, database_path")
        d = driver or "psycopg2"
        return URL.create(
            f"postgresql+{d}",
            username=str(user),
            password=str(password) or None,
            host=str(host),
            port=int(port),
            database=str(database),
        )

    if dialect in ("mysql", "mariadb"):
        if None in (host, port, database):
            raise ValueError("MySQL/MariaDB requires host, port, database_path")
        d = driver or "pymysql"
        return URL.create(
            f"mysql+{d}",
            username=str(user),
            password=str(password) or None,
            host=str(host),
            port=int(port),
            database=str(database),
        )

    if dialect == "sqlite":
        if database is None:
            raise ValueError("SQLite requires database_path")
        return URL.create("sqlite", database=str(database))

    raise ValueError(f"Unsupported database_dialect {dialect!r} for SofIA Light probe")


def probe_sql(cfg: dict[str, Any]) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        url = build_sqlalchemy_url(cfg)
    except ValueError as e:
        return _fail(str(e))

    dialect = (cfg.get("database_dialect") or "").strip().lower()
    connect_args: dict[str, Any] = {}
    if dialect in ("mysql", "mariadb"):
        connect_args["connect_timeout"] = 8
    if dialect in ("postgresql", "postgres", "psycopg2"):
        connect_args["connect_timeout"] = 8

    eng = None
    try:
        eng = create_engine(url, pool_pre_ping=True, connect_args=connect_args)
        with eng.connect() as conn:
            conn.execute(text("SELECT 1"))
            sample: dict[str, Any] = {"dialect": dialect}
            if dialect in ("postgresql", "postgres", "psycopg2"):
                r = conn.execute(
                    text(
                        "SELECT table_schema, table_name FROM information_schema.tables "
                        "WHERE table_schema NOT IN ('pg_catalog','information_schema') "
                        "ORDER BY table_schema, table_name LIMIT 8"
                    )
                )
                sample["tables"] = [
                    {"schema": row[0], "name": row[1]} for row in r.fetchall()
                ]
            elif dialect in ("mysql", "mariadb"):
                r = conn.execute(
                    text(
                        "SELECT TABLE_SCHEMA, TABLE_NAME FROM information_schema.tables "
                        "WHERE TABLE_SCHEMA NOT IN ('information_schema','mysql','performance_schema','sys') "
                        "ORDER BY TABLE_SCHEMA, TABLE_NAME LIMIT 8"
                    )
                )
                sample["tables"] = [
                    {"schema": row[0], "name": row[1]} for row in r.fetchall()
                ]
            elif dialect == "sqlite":
                r = conn.execute(
                    text(
                        "SELECT name, type FROM sqlite_master "
                        "WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' LIMIT 8"
                    )
                )
                sample["objects"] = [
                    {"name": row[0], "type": row[1]} for row in r.fetchall()
                ]
        return _ok(sample)
    except Exception as e:
        logger.warning("SQL probe failed: %s", e, exc_info=True)
        return _fail(f"Could not connect or query: {e}")
    finally:
        if eng is not None:
            eng.dispose()


def probe_git(cfg: dict[str, Any]) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        import requests
    except ImportError:
        return _fail("requests is not installed")

    repo_url = (cfg.get("repo_url") or "").strip().rstrip("/")
    user_name = cfg.get("user_name")
    user_pat = cfg.get("user_pat")
    if not repo_url or not user_name or not user_pat:
        return _fail("repo_url, user_name and user_pat are required")

    http_url = f"https://{repo_url}"
    if not http_url.endswith(".git"):
        http_url = http_url + ".git"
    try:
        r = requests.get(
            http_url,
            auth=(str(user_name), str(user_pat)),
            timeout=15,
            allow_redirects=True,
        )
        if not r.ok:
            return _fail(f"HTTP {r.status_code} from Git host")
        return _ok({"reachable": True, "http_status": r.status_code})
    except Exception as e:
        logger.warning("Git probe failed: %s", e, exc_info=True)
        return _fail(str(e))


def probe_s3(cfg: dict[str, Any]) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        import boto3
        from botocore.exceptions import BotoCoreError, ClientError
    except ImportError:
        return _fail("boto3 is not installed")

    try:
        client = boto3.client(
            "s3",
            aws_access_key_id=cfg.get("aws_access_key_id"),
            aws_secret_access_key=cfg.get("aws_secret_access_key"),
            region_name=cfg.get("aws_region"),
        )
        bucket = cfg.get("bucket_name")
        prefix = (cfg.get("path_prefix") or "").lstrip("/")
        kwargs: dict[str, Any] = {"Bucket": bucket, "MaxKeys": 8}
        if prefix:
            kwargs["Prefix"] = prefix
        out = client.list_objects_v2(**kwargs)
        keys = [o["Key"] for o in (out.get("Contents") or [])]
        return _ok(
            {"bucket": bucket, "object_keys": keys, "truncated": out.get("IsTruncated")}
        )
    except (ClientError, BotoCoreError, Exception) as e:
        logger.warning("S3 probe failed: %s", e, exc_info=True)
        return _fail(str(e))


def probe_sharepoint(
    cfg: dict[str, Any],
) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        from office365.runtime.auth.client_credential import ClientCredential
        from office365.sharepoint.client_context import ClientContext
    except ImportError:
        return _fail("Office365-REST-Python-Client is not installed")

    try:
        ctx = ClientContext(cfg["site_url"]).with_credentials(
            ClientCredential(cfg["client_id"], cfg["client_secret"])
        )
        web = ctx.web
        ctx.load(web)
        ctx.execute_query()
        title = getattr(web, "title", None)
        return _ok({"web_title": title, "url": cfg.get("site_url")})
    except Exception as e:
        logger.warning("SharePoint probe failed: %s", e, exc_info=True)
        return _fail(str(e))


def probe_drive(cfg: dict[str, Any]) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        from google.oauth2.service_account import Credentials
        from googleapiclient.discovery import build
    except ImportError:
        return _fail("google-api-python-client / google-auth is not installed")

    try:
        info = cfg.get("service_account_json")
        if not isinstance(info, dict):
            return _fail("service_account_json must be an object")
        scopes = ["https://www.googleapis.com/auth/drive.readonly"]
        credentials = Credentials.from_service_account_info(info, scopes=scopes)
        client = build("drive", "v3", credentials=credentials, cache_discovery=False)
        res = (
            client.files()
            .list(pageSize=5, fields="files(id,name,mimeType)", supportsAllDrives=True)
            .execute()
        )
        files = res.get("files") or []
        return _ok({"files": files})
    except Exception as e:
        logger.warning("Google Drive probe failed: %s", e, exc_info=True)
        return _fail(str(e))


def probe_smb(cfg: dict[str, Any]) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        from smb.SMBConnection import SMBConnection
    except ImportError:
        return _fail("pysmb is not installed")

    try:
        server = cfg["server_name"]
        port = int(cfg.get("port", 445))
        username = cfg["username"]
        password = cfg["password"]
        domain = cfg.get("domain") or ""
        share = cfg["share_name"]
        conn = SMBConnection(
            username,
            password,
            "gratiamesh",
            server,
            domain=domain,
            use_ntlm_v2=True,
            is_direct_tcp=True,
        )
        ok = conn.connect(server, port)
        if not ok:
            conn.close()
            return _fail("SMB connect() returned False")
        try:
            files = conn.listPath(share, "/")
            names = [f.filename for f in files if f.filename not in (".", "..")][:12]
            return _ok({"share": share, "root_entries": names})
        finally:
            conn.close()
    except Exception as e:
        logger.warning("SMB probe failed: %s", e, exc_info=True)
        return _fail(str(e))


def probe_sharepoint_graph(
    cfg: dict[str, Any],
) -> tuple[bool, str | None, dict[str, Any] | None]:
    try:
        import httpx
    except ImportError:
        return _fail("httpx is not installed")

    tenant = cfg.get("tenant_id")
    client_id = cfg.get("client_id")
    client_secret = cfg.get("client_secret")
    hostname = (cfg.get("site_hostname") or "").strip()
    site_path = (cfg.get("site_path") or "").strip().strip("/")

    if not all([tenant, client_id, client_secret, hostname]):
        return _fail(
            "tenant_id, client_id, client_secret and site_hostname are required"
        )

    try:
        token_url = f"https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token"
        with httpx.Client(timeout=30.0) as client:
            tr = client.post(
                token_url,
                data={
                    "client_id": client_id,
                    "client_secret": client_secret,
                    "scope": "https://graph.microsoft.com/.default",
                    "grant_type": "client_credentials",
                },
            )
            if tr.status_code != 200:
                return _fail(f"Token endpoint HTTP {tr.status_code}: {tr.text[:200]}")
            access = tr.json().get("access_token")
            if not access:
                return _fail("No access_token in token response")

            if site_path:
                site_resource = f"{hostname}:/{site_path.lstrip('/')}"
            else:
                site_resource = f"{hostname}:/"
            enc = quote(site_resource, safe="/:")
            site_url = f"https://graph.microsoft.com/v1.0/sites/{enc}"
            sr = client.get(
                site_url,
                headers={"Authorization": f"Bearer {access}"},
            )
            if sr.status_code != 200:
                return _fail(f"Graph sites API HTTP {sr.status_code}: {sr.text[:200]}")
            body = sr.json()
            return _ok(
                {
                    "site_id": body.get("id"),
                    "display_name": body.get("displayName"),
                    "web_url": body.get("webUrl"),
                }
            )
    except Exception as e:
        logger.warning("SharePoint Graph probe failed: %s", e, exc_info=True)
        return _fail(str(e))


_PROBERS: dict[str, Any] = {
    "sql": probe_sql,
    "git": probe_git,
    "s3": probe_s3,
    "sharepoint": probe_sharepoint,
    "drive": probe_drive,
    "smb": probe_smb,
    "sharepoint-graph": probe_sharepoint_graph,
}


def probe_datasource(
    dtype: str, cfg: dict[str, Any]
) -> tuple[bool, str | None, dict[str, Any] | None]:
    fn = _PROBERS.get(dtype)
    if not fn:
        return _fail(f"No probe implemented for type {dtype!r}")
    return fn(cfg)
