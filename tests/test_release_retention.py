import hashlib
import importlib.util
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from email.message import Message
from urllib.request import HTTPRedirectHandler
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location('retention',ROOT/'scripts/release_retention.py')
r=importlib.util.module_from_spec(spec);spec.loader.exec_module(r)


def release(tag):
    return {'tag_name':tag,'draft':False,'prerelease':False,'published_at':'2026-11-04T00:00:00Z','assets':[]}


class ReleaseRetentionTests(unittest.TestCase):
    def test_known_types_and_numeric_versions(self):
        self.assertEqual(r.identity('macos-v2.10.3'),('macos',(2,10,3),None))
        self.assertEqual(r.identity('windows-support-v0.8.59-'+'a'*12)[0],'windows-support')
        for tag in ('other-v1.0.0','macos-v1.0.0-dev','windows-support-v1.0.0','macos-v1.0.0-42'):
            self.assertIsNone(r.identity(tag))
        self.assertTrue(r.older(release('macos-v1.9.0'),release('macos-v1.10.0')))
        self.assertTrue(r.older(release('android-v1.0.0-10'),release('android-v1.0.0-11')))

    def fixture_assets(self,tag,names):
        item=release(tag);data=b'synthetic verified asset'
        sums=''.join(hashlib.sha256(data).hexdigest()+'  '+name+'\n' for name in names).encode()
        for name,raw in [(name,data) for name in names]+[('SHA256SUMS',sums)]:
            item['assets'].append({'name':name,'state':'uploaded','size':len(raw),
                'digest':'sha256:'+hashlib.sha256(raw).hexdigest(),'browser_download_url':'https://example.test/'+name})
        def gh(*args):
            self.assertEqual(args[:2],('release','download'))
            (Path(args[args.index('--dir')+1])/'SHA256SUMS').write_bytes(sums)
        return item,gh

    def test_every_published_asset_matches_the_uploaded_checksums(self):
        item,gh=self.fixture_assets('macos-v1.0.0',['app.dmg']);seen=[]
        with patch.object(r,'gh',side_effect=gh):r.verify(item,lambda asset:seen.append(asset['name']))
        self.assertEqual(set(seen),{'app.dmg','SHA256SUMS'})
        item['assets'][0]['digest']='sha256:'+'0'*64
        with patch.object(r,'gh',side_effect=gh),self.assertRaisesRegex(ValueError,'verification failed'):r.verify(item,lambda a:None)

    def test_both_windows_variants_are_required_before_cleanup(self):
        item,gh=self.fixture_assets('windows-v1.0.0',['normal.exe'])
        with patch.object(r,'gh',side_effect=gh),self.assertRaisesRegex(ValueError,'Both Windows'):r.verify(item,lambda a:None)
        item,gh=self.fixture_assets('windows-v1.0.0',['normal.exe','with-embeddinggemma-2.exe'])
        with patch.object(r,'gh',side_effect=gh):r.verify(item,lambda a:None)

    def test_private_asset_availability_authenticates_only_to_the_github_api(self):
        headers = Message()
        headers['Content-Type'] = 'application/octet-stream'
        headers['Content-Range'] = 'bytes 0-0/42'
        with patch.dict(os.environ, {'GH_TOKEN': 'synthetic-token'}), \
             patch.object(r.urllib.request, 'urlopen') as open_url:
            response = open_url.return_value.__enter__.return_value
            response.status = 206
            response.headers = headers
            response.read.return_value = b'x'
            r.available({'id': 17, 'size': 42})
        request = open_url.call_args.args[0]
        self.assertEqual(request.full_url, 'https://api.github.com/repos/mumg/ai_secretary/releases/assets/17')
        self.assertEqual(request.get_header('Authorization'), 'Bearer synthetic-token')
        redirected = HTTPRedirectHandler().redirect_request(
            request, None, 302, 'Found', {}, 'https://release-assets.example.test/signed',
        )
        self.assertIsNone(redirected.get_header('Authorization'))
        self.assertEqual(redirected.get_header('Range'), 'bytes=0-0')
        response.read.assert_called_once_with(1)

    def test_cleanup_runs_only_after_verification_and_preserves_other_types(self):
        old,new,other=map(release,('macos-v1.0.0','macos-v1.0.1','windows-v1.0.0'));events=[]
        with patch.object(r,'releases',side_effect=[[old,new,other],[new,other]]),\
             patch.object(r,'verify',side_effect=lambda x:events.append(('verify',x['tag_name']))),\
             patch.object(r,'gh',side_effect=lambda *args:events.append(args)):
            r.retain(new['tag_name'])
        self.assertEqual(events[0],('verify',new['tag_name']))
        deleted=[e for e in events if e[:2]==('release','delete')]
        self.assertEqual(len(deleted),1);self.assertEqual(deleted[0][2],old['tag_name'])
        self.assertNotIn('--cleanup-tag',deleted[0]);self.assertIn(r.REPO,deleted[0])
        self.assertEqual(events[-1],('release','edit',new['tag_name'],'--repo',r.REPO,'--latest'))

    def test_failed_verification_keeps_previous_release(self):
        old,new=map(release,('macos-v1.0.0','macos-v1.0.1'))
        with patch.object(r,'releases',return_value=[old,new]),patch.object(r,'verify',side_effect=ValueError('bad asset')),patch.object(r,'gh') as gh:
            with self.assertRaisesRegex(ValueError,'bad asset'):r.retain(new['tag_name'])
            gh.assert_not_called()

    def test_newer_release_is_not_deleted_by_late_old_publication(self):
        old,new=map(release,('macos-v1.0.0','macos-v1.0.1'))
        with patch.object(r,'releases',side_effect=[[old,new],[new]]),patch.object(r,'verify') as verify,patch.object(r,'gh') as gh:
            r.retain(old['tag_name'])
            verify.assert_called_once_with(new)
            deleted=[call.args[2] for call in gh.call_args_list if call.args[:2]==('release','delete')]
            self.assertEqual(deleted,[old['tag_name']])

    def test_validation_build_and_wrong_source_do_not_modify_public_releases(self):
        with patch.object(r,'releases',return_value=[]),patch.object(r,'gh') as gh:
            r.retain('macos-v1.0.0',allow_missing=True);gh.assert_not_called()
        item=release('macos-v1.0.0');item['body']='Source commit: '+'b'*40
        with patch.object(r,'releases',return_value=[item]),patch.object(r,'gh') as gh:
            r.retain(item['tag_name'],'a'*40);gh.assert_not_called()

    def test_ambiguous_utility_ancestry_is_preserved(self):
        a,b=map(release,('windows-support-v1.0.0-'+'a'*12,'windows-support-v1.0.0-'+'b'*12))
        with patch.object(r.subprocess,'run',return_value=subprocess.CompletedProcess([],1)):
            with self.assertRaisesRegex(ValueError,'ambiguous'):r.older(a,b)

    def test_real_cleanup_cannot_run_from_a_local_shell(self):
        env={k:v for k,v in os.environ.items() if k!='GITHUB_ACTIONS'}
        result=subprocess.run(['python3',str(ROOT/'scripts/release_retention.py')],env=env,capture_output=True,text=True)
        self.assertNotEqual(result.returncode,0);self.assertIn('only in GitHub Actions',result.stderr)

if __name__=='__main__':unittest.main()
