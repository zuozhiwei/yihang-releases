#!/usr/bin/python3
"""Take a private SQLite snapshot, retaining exactly the referenced immutable files."""
import os,sqlite3,tempfile,shutil,datetime,contextlib,re,hashlib
from pathlib import Path
os.umask(0o077)
base=Path('/var/lib/allstack')
backup=Path('/var/backups/allstack')
now=datetime.datetime.now(datetime.timezone.utc)
name=now.strftime('%Y%m%dT%H%M%SZ')
previous=sorted((d for d in backup.iterdir() if re.fullmatch(r'[0-9]{8}T[0-9]{6}Z',d.name) and not d.is_symlink() and d.is_dir()),reverse=True)
with tempfile.TemporaryDirectory(prefix='.writing-',dir=backup) as work:
    tmp=Path(work)
    out=tmp/'copy'
    (out/'releases').mkdir(parents=True)
    with contextlib.closing(sqlite3.connect((base/'server.db').as_uri()+'?mode=ro',uri=True,timeout=15)) as src, contextlib.closing(sqlite3.connect(out/'server.db')) as dst:
        src.backup(dst,pages=256)
        assert dst.execute("PRAGMA integrity_check").fetchall()==[('ok',)]
        # Pre-migration snapshots contain only local packages.
        columns={row[1] for row in dst.execute('PRAGMA table_info(desktop_releases)')}
        where=' WHERE local_copy=1' if 'local_copy' in columns else ''
        for uid,size,digest in dst.execute('SELECT id,size,sha256 FROM desktop_releases'+where):
            if not re.fullmatch('[0-9a-f]{32}',uid):raise ValueError('unexpected release ID')
            file=base/'releases'/(uid+'.bin')
            if file.is_symlink() or not file.is_file() or file.stat().st_size!=size:raise ValueError('check package files')
            dest=out/'releases'/file.name
            for old in previous[:1]:
                saved=old/'releases'/file.name
                if saved.is_file() and not saved.is_symlink() and saved.stat().st_size==size:
                    with saved.open('rb') as f:
                        if hashlib.file_digest(f,'sha256').hexdigest()==digest:
                            os.link(saved,dest)
            if not dest.exists():
                shutil.copyfile(file,dest)
                with dest.open('rb') as f:
                    if hashlib.file_digest(f,'sha256').hexdigest()!=digest:raise ValueError('package checksum mismatch')
    out.rename(backup/name)
for entry in backup.iterdir():
    if re.fullmatch(r'[0-9]{8}T[0-9]{6}Z',entry.name) and not entry.is_symlink() and entry.is_dir() and (entry/'server.db').is_file():
        stamp=datetime.datetime.strptime(entry.name,'%Y%m%dT%H%M%SZ').replace(tzinfo=datetime.timezone.utc)
        if stamp<now-datetime.timedelta(days=7):shutil.rmtree(entry)
print('Backup verified',name)
