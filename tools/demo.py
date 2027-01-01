"""Assemble la démo web (dossier de sortie en argument) à partir des vraies pages."""
import pathlib,shutil,sys
R=pathlib.Path(__file__).resolve().parent.parent;O=pathlib.Path(sys.argv[1]);O.mkdir(parents=True,exist_ok=True)
for f in['tile.css','font.css','tile.js','icons.js']:shutil.copy(R/'web'/f,O/f)
for f in['index.html','deck-data.js','fake-pc.js','fake-api.js','covers.js']:shutil.copy(R/'demo'/f,O/f)
s=(R/'web/deck.html').read_text();a='android=/Android/.test(navigator.userAgent)';assert a in s
s=s.replace(a,'android=true').replace('<script src="icons.js">','<script src="deck-data.js"></script><script src="covers.js"></script><script src="fake-pc.js"></script><script src="icons.js">',1)
(O/'tablette.html').write_text(s)
s=(R/'web/edit.html').read_text()
(O/'editeur.html').write_text(s.replace('<script src="icons.js">','<script src="deck-data.js"></script><script src="fake-api.js"></script><script src="icons.js">',1))
# Les deux vues tournent dans des cadres isolés, qui n'ont pas le droit de charger d'autres fichiers : on y met tout.
import re
for n in['tablette.html','editeur.html']:
    s=(O/n).read_text()
    s=re.sub(r'<link rel="stylesheet" href="([\w.-]+)">',lambda m:'<style>'+(O/m[1]).read_text()+'</style>',s)
    s=re.sub(r'<script src="([\w.-]+)"></script>',lambda m:'<script>'+(O/m[1]).read_text().replace('</script','<\\/script')+'</script>',s)
    assert 'src="' not in s.split('<body')[0] and '<script src=' not in s and '<link rel="stylesheet"' not in s
    (O/n).write_text(s)
for f in['tile.css','tile.js','icons.js','fake-pc.js','fake-api.js','covers.js']:(O/f).unlink()
