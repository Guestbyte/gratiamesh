"""Cliente boto3 por StorageSource o credenciales temporales (prueba de conexión)."""

from __future__ import annotations

import logging
from typing import TYPE_CHECKING, Any, Optional

logger = logging.getLogger(__name__)

if TYPE_CHECKING:
    from backend.models.storage_config import StorageSource


def _normalize_endpoint(endpoint_url: str, use_ssl: bool) -> str:
    url = (endpoint_url or "").strip()
    if not url:
        return ""
    if url.startswith("http://") or url.startswith("https://"):
        return url
    scheme = "https" if use_ssl else "http"
    return f"{scheme}://{url}"


def build_s3_client(
    *,
    endpoint_url: str,
    access_key: str,
    secret_key: str,
    region: str,
    use_ssl: bool,
    addressing_style: str,
) -> Any:
    import boto3
    from botocore.config import Config

    style = "path" if addressing_style == "path" else "virtual"
    cfg = Config(
        signature_version="s3v4",
        s3={"addressing_style": style},
        connect_timeout=5,
        read_timeout=20,
        retries={"max_attempts": 2},
    )
    ep = _normalize_endpoint(endpoint_url, use_ssl)
    return boto3.client(
        "s3",
        endpoint_url=ep,
        aws_access_key_id=access_key,
        aws_secret_access_key=secret_key,
        config=cfg,
        region_name=region or "us-east-1",
    )


def client_from_storage_source(
    source: StorageSource, access_key: str, secret_key: str
) -> Any:
    return build_s3_client(
        endpoint_url=source.endpoint_url,
        access_key=access_key,
        secret_key=secret_key,
        region=source.region,
        use_ssl=source.use_ssl,
        addressing_style=source.addressing_style,
    )


def test_s3_connection(
    *,
    endpoint_url: str,
    access_key: str,
    secret_key: str,
    region: str,
    use_ssl: bool,
    addressing_style: str,
    bucket_name: Optional[str] = None,
) -> tuple[bool, str, list[str]]:
    """
    Prueba credenciales: HeadBucket si hay bucket, si no ListBuckets.
    """
    try:
        client = build_s3_client(
            endpoint_url=endpoint_url,
            access_key=access_key,
            secret_key=secret_key,
            region=region,
            use_ssl=use_ssl,
            addressing_style=addressing_style,
        )
        sample: list[str] = []
        if bucket_name and bucket_name.strip():
            client.head_bucket(Bucket=bucket_name.strip())
            return True, f"Bucket {bucket_name!r} reachable", [bucket_name.strip()]
        resp = client.list_buckets()
        for b in resp.get("Buckets") or []:
            name = b.get("Name")
            if name:
                sample.append(name)
            if len(sample) >= 20:
                break
        return True, "Connected (list_buckets ok)", sample
    except Exception as e:
        logger.warning(f"S3 test connection failed: {e}")
        return False, str(e), []
