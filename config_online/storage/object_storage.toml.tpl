bucket = "wt-media"
upload_max_bytes = 268435456
upload_timeout = '5m'
endpoint = "s3.oss.longyanyue.cn"
prefix = ''
presign_ttl = '15m'
region = 'garage'
use_ssl = true
legacy_bucket = 'data'
legacy_prefix = {{WT_OBJECT_STORAGE_PREFIX}}
files_public_base_url = 'https://wt-media.bucket.oss.longyanyue.cn'

# Enable only after the public origin rejects system image and thumbnail reads.
files_private_prefixes_verified = {{WT_FILES_PRIVATE_PREFIXES_VERIFIED}}
