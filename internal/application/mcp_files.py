"""Fixed Linux helper invoked with an isolated interpreter and a JSON request on stdin."""
import fcntl
import hashlib
import json
import os
import re
import secrets
import stat
import sys

LIMIT = 65536
DIR = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW


def directory(parts, write=False):
    fd = os.open('/', DIR)
    for part in parts:
        child = os.open(part, DIR, dir_fd=fd)
        if write:
            st = os.fstat(child)
            if st.st_uid not in (0, os.geteuid()) or st.st_mode & 0o022:
                raise ValueError('directory can be replaced by another user')
        os.close(fd)
        fd = child
    return fd


def regular_marker(fd, name):
    try:
        return stat.S_ISREG(os.stat(name, dir_fd=fd, follow_symlinks=False).st_mode)
    except FileNotFoundError:
        return False


def listing(fd, tool, keyword):
    markers = {'Dockerfile', 'compose.yaml', 'compose.yml', 'docker-compose.yaml', 'docker-compose.yml', 'Chart.yaml'}
    rows = []
    with os.scandir(fd) as entries:
        for index, entry in enumerate(entries):
            if index >= 2048:
                raise ValueError('directory too large')
            name = entry.name
            if not re.fullmatch(r'[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}', name) or keyword.casefold() not in name.casefold():
                continue
            is_dir = entry.is_dir(follow_symlinks=False)
            if not is_dir and not entry.is_file(follow_symlinks=False):
                continue
            if tool == 'find_deployment':
                if is_dir:
                    child = os.open(name, DIR, dir_fd=fd)
                    try:
                        if not any(regular_marker(child, marker) for marker in markers):
                            continue
                    finally:
                        os.close(child)
                elif name not in markers:
                    continue
            rows.append({'name': name, 'directory': is_dir})
            if len(rows) > 512:
                raise ValueError('result too large')
    return sorted(rows, key=lambda row: row['name'])


def file_request(parent, name, req):
    write = req['tool'] == 'update_file'
    # A directory lock survives atomic replacement of the target inode.
    fcntl.flock(parent, (fcntl.LOCK_EX if write else fcntl.LOCK_SH) | fcntl.LOCK_NB)
    fd = os.open(name, os.O_RDONLY | os.O_NONBLOCK | os.O_NOFOLLOW, dir_fd=parent)
    with os.fdopen(fd, 'rb') as source:
        original = os.fstat(fd)
        def checked(st):
            return stat.S_ISREG(st.st_mode) and not st.st_mode & 0o7111 and st.st_nlink == 1 and st.st_size <= LIMIT
        if not checked(original):
            raise ValueError('invalid file')
        data = source.read(LIMIT + 1)
        if len(data) > LIMIT:
            raise ValueError('file too large')
        text = data.decode('utf-8')
        if '\x00' in text:
            raise ValueError('binary file')
        version = hashlib.sha256(data).hexdigest()
        if not write:
            return {'text': text, 'version': version}
        if req['version'] != version:
            raise ValueError('version changed')
        json.loads(text)
        data = req['text'].encode('utf-8')
        json.loads(data)
        if len(data) > LIMIT or os.listxattr(fd):
            raise ValueError('unsupported file')
        tmp = '.mcp-' + secrets.token_hex(16)
        tmpfd = os.open(tmp, os.O_CREAT | os.O_EXCL | os.O_WRONLY | os.O_NOFOLLOW, 0o600, dir_fd=parent)
        try:
            with os.fdopen(tmpfd, 'wb') as dest:
                dest.write(data)
                dest.flush()
                os.fchown(tmpfd, original.st_uid, original.st_gid)
                os.fchmod(tmpfd, stat.S_IMODE(original.st_mode))
                os.fsync(tmpfd)
                now = os.stat(name, dir_fd=parent, follow_symlinks=False)
                if not os.path.samestat(now, original) or now.st_ctime_ns != original.st_ctime_ns:
                    raise ValueError('file changed')
                os.replace(tmp, name, src_dir_fd=parent, dst_dir_fd=parent)
                os.fsync(parent)
        finally:
            try:
                os.unlink(tmp, dir_fd=parent)
            except FileNotFoundError:
                pass
        return {'version': hashlib.sha256(data).hexdigest()}


def main():
    req = json.load(sys.stdin)
    if req['tool'] == 'update_file':
        target = req['path']
        business = r'/srv/[A-Za-z0-9_-]+/data/(?:data|records|orders|products|inventory|catalog|settings|business-[a-z0-9][a-z0-9_-]{0,100})\.json'
        sensitive = r'credential|password|passwd|secret|token|private[-_]?key|api[-_]?key|(?:^|/)(?:auth|shadow|keyring)(?:[./_-]|$)'
        if not re.fullmatch(business, target) or re.search(sensitive, target, re.I):
            raise ValueError('unsupported business file')
    parts = req['path'].split('/')[1:]
    folder = req['tool'] in ('list_dir', 'find_deployment')
    parent = directory(parts if folder else parts[:-1], req['tool'] == 'update_file')
    try:
        result = listing(parent, req['tool'], req['keyword']) if folder else file_request(parent, parts[-1], req)
        print(json.dumps(result))
    finally:
        os.close(parent)


if __name__ == '__main__':
    main()
