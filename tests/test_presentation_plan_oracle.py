"""Check the live plan's independent oracle and portable skill resources."""
import importlib.util
import hashlib
import json
import tempfile
from pathlib import Path
import unittest

ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location('presentation_oracle',ROOT/'scripts/presentation_test_oracle.py')
oracle=importlib.util.module_from_spec(spec)
spec.loader.exec_module(oracle)

class PresentationPlanOracleTests(unittest.TestCase):
    def test_swap_goal_rejects_relabeling_without_moving_content(self):
        with tempfile.TemporaryDirectory() as directory:
            root=Path(directory);(root/'turns').mkdir()
            slides=[{'id':str(i),'title':f'Нейтральная тема {i}','blocks':[]} for i in range(1,12)]
            turn={'goal':'D12','goal_complete':True,'context':{'value':{'slides':slides}},'goal_baseline':{'context':{'value':{'slides':slides}}}}
            target=root/'turns/01.json'
            target.write_text(json.dumps(turn))
            result=oracle.verify_journey(root)
            self.assertIn('Physical slides 9 and 10 were not exchanged with all other content unchanged',result['checks'][0]['goal_failures'])
            moved=list(slides);moved[8],moved[9]=moved[9],moved[8]
            turn['context']['value']['slides']=moved
            target.write_text(json.dumps(turn))
            result=oracle.verify_journey(root)
            self.assertEqual(result['checks'][0]['goal_failures'],[])

    def test_numbers_keep_slide_boundaries_and_sentence_punctuation(self):
        self.assertTrue(oracle.contains_number('План 2032\n9\nСледующий раздел','2032'))
        self.assertTrue(oracle.contains_number('План на 2032.','2032'))
        self.assertTrue(oracle.contains_number('8 000 событий и 12\u00a0000 RPS','8000'))
        self.assertTrue(oracle.contains_number('8 000 событий и 12\u00a0000 RPS','12000'))
        self.assertFalse(oracle.contains_number('99,95%','99,5%'))
        self.assertFalse(oracle.contains_number('12000','12'))

    @unittest.skipUnless((ROOT/'skills/mts-presentation/SKILL.md').is_file(),
                         'requires the external mts-presentation skill in the local skills directory')
    def test_quick_guide_fits_one_resource_read_and_matches_assets(self):
        root=ROOT/'skills/mts-presentation'
        guide=(root/'references/quick-start.md').read_text()
        self.assertLessEqual(len(guide),16000)
        catalog=json.loads((root/'assets/catalog.json').read_text())
        for asset in catalog['images']:
            self.assertIn(asset['path'],guide)
            if asset['category']!='brand':
                self.assertIn(f"{asset['width_px']}×{asset['height_px']}",guide)
                self.assertIn(asset['title'],guide)
        theme=json.loads((root/'assets/theme.json').read_text())
        for value in theme.values():self.assertIn(str(value),guide)
        fonts={font['weight']:font for font in catalog['fonts'] if font['family']=='MTS Sans'}
        for weight in ('Regular','Bold'):
            font=fonts[weight]
            path=root/font['path']
            self.assertTrue(path.is_file())
            self.assertEqual(hashlib.sha256(path.read_bytes()).hexdigest(),font['sha256'])
            self.assertIn(font['id'],guide)

if __name__=='__main__':unittest.main()
