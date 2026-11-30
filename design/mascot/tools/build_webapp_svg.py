"""Собирает webapp/src/components/mascot.svg из слоёв (layers.json) и SVG настроений (../moods).

Общие слои (тело, голова, уши, листик, хвост) входят один раз, глаза, брови, рот и эффекты —
вариантами по настроениям. Лапы в поднятых позах рисует движок webapp (mascotRig.ts).
Запуск: python3 design/mascot/tools/moods.py && python3 design/mascot/tools/build_webapp_svg.py
"""
import os
import re
import xml.etree.ElementTree as ET

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.join(HERE, '..', '..', '..')
_src = open(os.path.join(HERE, 'moods.py')).read().split('def proc_arm')[0]
exec(_src)  # P(), S(), mx() и данные слоёв
NS='http://www.w3.org/2000/svg'; ET.register_namespace('',NS)
K=['no_pain','light','medium','strong','pill','sleep']
def ser(el): return re.sub(r' xmlns(:\w+)?="[^"]+"','',ET.tostring(el,encoding='unicode'))
tops={}
for k in K:
    r=ET.parse(os.path.join(HERE, '..', 'moods', f'tiger-{k}.svg')).getroot()
    tops[k]={c.get('id'):c for c in r}
def variants(gid,cls):
    v={}
    for k in K:
        el=tops[k].get(gid)
        inner='' if el is None or el.get('opacity')=='0' else ''.join(ser(c) for c in el)
        v.setdefault(inner,[]).append(k)
    return ''.join(f'<g class="{cls}" data-faces="{" ".join(ms)}" opacity="0">{inner}</g>' for inner,ms in v.items())
fx={}
for k in K:
    el=tops[k].get('extras')
    if el is None: continue
    for c in el: fx.setdefault(c.get('id'),ser(c))
pill=ser(tops['pill']['pill'])
AL=''.join(P(n) for n in ['arm_left','arm_left_shade','arm_left_stripes','paw_left','paw_left_shade'])
AR=''.join(P(n) for n in ['arm_right','arm_right_shade','arm_right_stripes','paw_right','paw_right_shade'])
feet=''.join(P(n) for n in ['foot_left','foot_left_toes','foot_right','foot_right_toes'])
leaf=('<g id="leaf">'+P('leaf_stem')+'<g id="leaf_left_group">'+P('leaf_left')+P('leaf_left_shadow')+'</g>'
      '<g id="leaf_right_group">'+P('leaf_right')+P('leaf_right_shadow')+'</g></g>')
leaf=leaf.replace('fill="#97BE1A"','fill="#97BE1A" class="lf-main"').replace('fill="#7BA20C"','fill="#7BA20C" class="lf-shade"')
svg=('<svg xmlns="http://www.w3.org/2000/svg" viewBox="120 60 1000 1160" role="img" aria-label="Тигрёнок Мигрёнок">'
 '<defs><clipPath id="clipOL" clipPathUnits="userSpaceOnUse"><rect id="clipOLr" x="-200" y="0" width="400" height="800"/></clipPath>'
 '<clipPath id="clipOR" clipPathUnits="userSpaceOnUse"><rect id="clipORr" x="-200" y="0" width="400" height="800"/></clipPath></defs>'
 '<g id="char">'
 f'<g id="tailRig">{P("tail_shape")}{P("tail_stripes")}</g>'
 f'<g id="body">{P("body_up_both")}<g id="sliverL">{P("body_sliver_left")}</g><g id="sliverR">{P("body_sliver_right")}</g>{P("body_shade")}{P("belly")}{P("body_stripes")}</g>'
 f'<g id="paws">{feet}<g id="armUnderL"></g><g id="armUnderR"></g><g id="armOrigL">{AL}</g><g id="armOrigR">{AR}</g></g>'
 f'<g id="headRig"><g id="ears"><g id="earL">{P("ear_left")}{P("ear_left_ring")}{P("ear_left_inner")}</g><g id="earR">{P("ear_right")}{P("ear_right_ring")}{P("ear_right_inner")}</g></g>'
 f'<g id="head">{P("head_shape")}{P("head_stripes")}{P("cheek_left")}{P("cheek_right")}</g>'
 f'<g id="muzzle">{P("muzzle_shape")}<g id="blush">{P("blush_left")}{P("blush_right")}</g>{P("nose")}</g></g>'
 f'<g id="propRig" opacity="0">{pill}</g>'
 '<g id="armOverL"></g><g id="armOverR"></g>'
 f'<g id="faceRig"><g id="eyes">{variants("eyes","fe")}</g><g id="brows">{variants("eyebrows","fb")}</g><g id="mouth">{variants("mouth","fm")}</g>{leaf}</g>'
 '<g id="fxRig">'+''.join(f'<g id="fx_{i}" opacity="0">{s}</g>' for i,s in fx.items())+'</g>'
 '</g></svg>')
out = os.path.join(ROOT, 'webapp', 'src', 'components', 'mascot.svg')
with open(out, 'w') as f:
    f.write(svg + '\n')
print(out, len(svg))
