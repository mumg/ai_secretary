"""Verify published artifacts before retaining one stable release of its type.

Run only in the source repository's GitHub Actions. Retention updates releases
and preserves Git tags.
"""
from __future__ import annotations
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import urllib.request

REPO = 'mumg/ai_secretary'
TYPES = ('windows-support', 'windows-cleaner', 'remote-macos', 'remote-windows',
         'remote-linux', 'linux-desktop', 'macos', 'windows', 'android')
PRIMARY = {'macos', 'windows', 'linux-desktop'}
WORKFLOWS = {'AI Secretary MacOS':'macos', 'AI Secretary Windows':'windows',
             'AI Secretary Linux':'linux-desktop', 'AI Secretary Remote macOS':'remote-macos',
             'AI Secretary Remote Windows':'remote-windows', 'AI Secretary Remote Linux':'remote-linux',
             'AI Secretary Remote Android':'android', 'AI Secretary Windows Support':'windows-support',
             'AI Secretary Windows Cleaner':'windows-cleaner'}


def identity(tag):
    for kind in TYPES:
        match = re.fullmatch(re.escape(kind) + r'-v(\d+)\.(\d+)\.(\d+)(?:-([a-f0-9]{12}|\d+))?', tag)
        if match:
            suffix = match[4]
            if kind in ('windows-support','windows-cleaner') and (not suffix or not re.fullmatch('[a-f0-9]{12}',suffix)):
                return None
            if kind == 'android' and suffix and not suffix.isdigit():
                return None
            if kind not in ('windows-support','windows-cleaner','android') and suffix:
                return None
            return kind, tuple(int(match[i]) for i in (1,2,3)), suffix
    return None


def gh(*args):
    return subprocess.check_output(['gh', *args], text=True).strip()


def releases():
    items=[]
    for page in range(1,101):
        batch=json.loads(gh('api',f'repos/{REPO}/releases?per_page=100&page={page}'))
        items.extend(batch)
        if len(batch)<100:return items
    raise ValueError('Release list exceeds the verification budget')


def published(item):
    return not item.get('draft') and not item.get('prerelease') and bool(item.get('published_at'))


def available(asset):
    asset_id = asset['id']
    if type(asset_id) is not int or asset_id <= 0:
        raise ValueError('Invalid release asset ID')
    request = urllib.request.Request(
        f'https://api.github.com/repos/{REPO}/releases/assets/{asset_id}',
        headers={'Accept': 'application/octet-stream', 'Range': 'bytes=0-0',
                 'User-Agent': 'AI-Secretary-release-verifier'},
    )
    # GitHub can redirect to a signed download URL on another host.
    request.add_unredirected_header('Authorization', f'Bearer {os.environ["GH_TOKEN"]}')
    with urllib.request.urlopen(request, timeout=60) as response:
        if response.status not in (200, 206) or response.headers.get_content_type() in (
            'application/json', 'application/vnd.github+json', 'text/html',
        ):
            raise ValueError('Release asset is not downloadable')
        if response.status == 206:
            if response.headers.get('Content-Range') != f'bytes 0-0/{asset["size"]}':
                raise ValueError('Release asset download size mismatch')
        else:
            length = response.headers.get('Content-Length')
            if length is not None and int(length) != asset['size']:
                raise ValueError('Release asset download size mismatch')
        if not response.read(1):
            raise ValueError('Release asset download is empty')


def verify(item, head=available):
    if not published(item):raise ValueError('Only published stable releases can replace a previous release')
    parsed=identity(item['tag_name'])
    if parsed is None:raise ValueError('Unknown release type')
    assets=item['assets'];by_name={x['name']:x for x in assets}
    if len(by_name)!=len(assets) or 'SHA256SUMS' not in by_name:raise ValueError('Missing or duplicate release assets')
    with tempfile.TemporaryDirectory() as directory:
        gh('release','download',item['tag_name'],'--repo',REPO,'--pattern','SHA256SUMS','--dir',directory)
        raw=(Path(directory)/'SHA256SUMS').read_bytes()
    expected={}
    for line in raw.decode('utf-8').splitlines():
        if not line.strip():continue
        match=re.fullmatch(r'([a-fA-F0-9]{64}) [ *](.+)',line)
        if not match or '/' in match[2] or '\\' in match[2] or match[2] in expected or match[2]=='SHA256SUMS':
            raise ValueError('Invalid published checksum manifest')
        expected[match[2]]=match[1].lower()
    if not expected or set(by_name)!=set(expected)|{'SHA256SUMS'}:raise ValueError('Published file list differs from verified checksums')
    if parsed[0]=='windows' and (sum(n.endswith('.exe') for n in expected)!=2 or not any('with-embeddinggemma-2' in n for n in expected)):
        raise ValueError('Both Windows installer variants are required')
    expected['SHA256SUMS']=hashlib.sha256(raw).hexdigest()
    for name,digest in expected.items():
        asset=by_name[name]
        if asset.get('state')!='uploaded' or asset.get('size',0)<=0 or asset.get('digest')!='sha256:'+digest:
            raise ValueError(f'Release asset verification failed: {name}')
        head(asset)


def older(candidate,target):
    a,b=identity(candidate['tag_name']),identity(target['tag_name'])
    if a[1]!=b[1]:return a[1]<b[1]
    if a[0]=='android':return int(a[2] or 0)<int(b[2] or 0)
    if a[0] in ('windows-support','windows-cleaner'):
        # Commit suffixes identify utility builds. Publication time is not proof
        # that a build contains newer code.
        result=subprocess.run(['git','merge-base','--is-ancestor',a[2],b[2]],capture_output=True)
        if result.returncode==0:return True
        reverse=subprocess.run(['git','merge-base','--is-ancestor',b[2],a[2]],capture_output=True)
        if reverse.returncode==0:return False
        raise ValueError('Utility build ancestry is newer or ambiguous; preserving releases')
    return False


def retain(tag,expected_sha=None,allow_missing=False):
    target_type=identity(tag)
    if target_type is None:raise ValueError('Unknown release tag')
    items=releases();target=next((x for x in items if x['tag_name']==tag),None)
    if target is None and allow_missing:
        print('No published release for this validation run');return
    if target is None:raise ValueError('Release does not exist')
    if expected_sha:
        binds=(tag.endswith('-'+expected_sha[:12]) if target_type[0] in ('windows-support','windows-cleaner') else
               'Source commit: '+expected_sha in target.get('body','').splitlines())
        if not binds:
            print('Run does not own the published release; leaving it unchanged');return
    group=[x for x in items if published(x) and identity(x['tag_name']) and identity(x['tag_name'])[0]==target_type[0]]
    # A late old publication must retain the numerically/ancestrally newest
    # verified release, rather than leave the old release beside it forever.
    for item in group:
        if item['tag_name']!=target['tag_name'] and not older(item,target):
            if not older(target,item):raise ValueError('Ambiguous release order; preserving all releases')
            target=item
    tag=target['tag_name']
    obsolete=[item for item in group if item['tag_name']!=tag]
    # No deletion can occur before every artifact of the replacement is verified.
    verify(target)
    for item in obsolete:
        gh('release','delete',item['tag_name'],'--repo',REPO,'--yes')
    remaining=releases()
    actual={x['tag_name'] for x in remaining if published(x) and identity(x['tag_name']) and identity(x['tag_name'])[0]==target_type[0]}
    if actual!={tag}:raise ValueError('Concurrent publication changed the retained release set')
    primary=[x for x in remaining if published(x) and identity(x['tag_name']) and identity(x['tag_name'])[0] in PRIMARY]
    if primary:
        latest=max(primary,key=lambda x:(identity(x['tag_name'])[1],x['published_at']))
        if latest['tag_name']!=tag:verify(latest)
        gh('release','edit',latest['tag_name'],'--repo',REPO,'--latest')
    print(f'Verified {tag}; removed {len(obsolete)} superseded releases of the same type')


def automatic_tag(workflow,sha):
    if workflow not in WORKFLOWS or not re.fullmatch('[a-f0-9]{40}',sha):raise ValueError('Invalid release workflow identity')
    version=subprocess.check_output(['git','show',sha+':version'],text=True).strip()
    if not re.fullmatch(r'\d+\.\d+\.\d+',version):raise ValueError('Invalid source version')
    kind=WORKFLOWS[workflow]
    if kind=='android':
        # Android encodes its build number in the tag. Select it from the
        # published release that is bound to this exact source commit.
        matches=[x['tag_name'] for x in releases() if identity(x['tag_name']) and identity(x['tag_name'])[:2]==(kind,tuple(map(int,version.split('.'))))
                 and 'Source commit: '+sha in x.get('body','').splitlines()]
        return matches[0] if len(matches)==1 else f'android-v{version}'
    return f'{kind}-v{version}'+('-'+sha[:12] if kind in ('windows-support','windows-cleaner') else '')


if __name__=='__main__':
    if os.environ.get('GITHUB_ACTIONS')!='true':raise SystemExit('Release verification and cleanup run only in GitHub Actions')
    if os.environ.get('GITHUB_REPOSITORY') != REPO:
        raise SystemExit('Release verification and cleanup require the source repository')
    tag=os.environ.get('RELEASE_TAG','').strip()
    sha=None if tag else os.environ.get('RELEASE_SOURCE_SHA','')
    retain(tag or automatic_tag(os.environ.get('RELEASE_WORKFLOW',''),sha),sha,allow_missing=not bool(tag))
