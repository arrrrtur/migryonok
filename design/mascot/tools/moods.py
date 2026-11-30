import json, os, re
import cairosvg
HERE=os.path.dirname(os.path.abspath(__file__))
OUT=os.path.join(HERE,'..')
data=json.load(open(os.path.join(HERE,'layers.json')))
items={it['name']:it for G in data for it in G['items']}
def P(name,extra=''):
    it=items[name]
    if not it['paths'] or name=='muzzle_shade': return ''
    ps=[f'<path d="{d}" fill="{it["color"]}"/>' for d,tx,ty in it['paths']]
    if len(ps)==1: return ps[0].replace('<path ',f'<path id="{name}" {extra} ')
    return f'<g id="{name}" {extra}>'+''.join(ps)+'</g>'
E='#411E0A'; BR='#793318'
def S(d,w=9,c=E,i=''): return f'<path {("id=%s"%chr(34)+i+chr(34)) if i else ""} d="{d}" stroke="{c}" stroke-width="{w}" fill="none" stroke-linecap="round" stroke-linejoin="round"/>'
def mx(d): return re.sub(r'(-?\d+\.?\d*) (-?\d+\.?\d*)',lambda m:f'{1195-float(m.group(1)):g} {m.group(2)}',d)
def recolor(svg,frm,to): return svg.replace(f'fill="{frm}"',f'fill="{to}"')
VB='viewBox="80 -60 1060 1350"'

import math
def proc_arm(name,S,Pp,mirror=False):
    dx,dy=Pp[0]-S[0],Pp[1]-S[1]; L=math.hypot(dx,dy); th=math.degrees(math.atan2(dy,dx))-90
    w0,w1=56,50  # полуширина у плеча / у лапы
    k=-1 if mirror else 1  # +x в локальных координатах = внешняя сторона для левой руки после поворота
    # внутренняя сторона руки (к центру тела) — тень, чтобы рука читалась на фоне головы
    arm=f'M{-w0} 0 C{-w0} {-w0} {w0} {-w0} {w0} 0 L{w1} {L-10} L{-w1} {L-10} Z'
    si=-k  # знак внутренней стороны
    shade=f'M{si*w0} 0 L{si*(w0-16)} 0 L{si*(w1-14)} {L-10} L{si*w1} {L-10} Z'
    def stripe(y):
        e=-si*w1
        return f'M{e} {y-15} Q{e+si*34} {y-10} {e+si*62} {y+3} Q{e+si*34} {y+9} {e} {y+15} Z'
    st=''.join(f'<path d="{stripe(L*f)}" fill="#793318"/>' for f in ((0.3,0.55) if L>220 else ()))
    pw=name.replace('arm','paw')
    g=(f'<g id="{name}" transform="translate({S[0]} {S[1]}) rotate({th:.1f})">'
       f'<path id="{name}_shape" d="{arm}" fill="#FD9126"/>'
       f'<path id="{name}_shade" d="{shade}" fill="#E87014"/>'
       f'<g id="{name}_stripes">{st}</g>'
       f'<g id="{pw}"><ellipse cx="0" cy="{L-6}" rx="62" ry="56" fill="#FDEAD0"/>'
       f'<path d="M-52 {L+14} Q0 {L+58} 52 {L+14} Q0 {L+40} -52 {L+14} Z" fill="#F8D7AF"/>'
       f'<path d="M-22 {L+24} L-24 {L+42} M0 {L+28} L0 {L+46} M22 {L+24} L24 {L+42}" stroke="#E9C59A" stroke-width="7" stroke-linecap="round"/></g></g>')
    return g

def build(m):
    o=[]
    o.append('<g id="tail">'+P('tail_shape')+P('tail_stripes')+'</g>')
    bs={'head':'body_up_both','hug':'body_up_both','head_one':'body_up_left'}.get(m.get('arms'),'body_shape')
    o.append('<g id="body">'+P(bs).replace(f'id="{bs}"','id="body_shape"')+P('body_shade')+P('belly')+P('body_stripes')+'</g>')
    UL='<g id="arm_left" %s>'+''.join(P('up_'+n) for n in ['arm_left','arm_left_shade','arm_left_stripes','paw_left','paw_left_shade'])+'</g>'
    UR='<g id="arm_right" %s>'+''.join(P('up_'+n) for n in ['arm_right','arm_right_shade','arm_right_stripes','paw_right','paw_right_shade'])+'</g>'
    AL='<g id="arm_left" %s>'+''.join(P(n) for n in ['arm_left','arm_left_shade','arm_left_stripes','paw_left','paw_left_shade'])+'</g>'
    AR='<g id="arm_right" %s>'+''.join(P(n) for n in ['arm_right','arm_right_shade','arm_right_stripes','paw_right','paw_right_shade'])+'</g>'
    up=m.get('arms') in ('head','head_one','hug')
    one=m.get('arms')=='head_one'
    feet=''.join(P(n) for n in ['foot_left','foot_left_toes','foot_right','foot_right_toes'])
    if not up: o.append('<g id="paws">'+feet+AL%''+AR%''+'</g>')
    elif one: o.append('<g id="paws">'+feet+AR%''+'</g>')
    else: o.append('<g id="paws">'+feet+'</g>')
    e=m.get('ear',0)
    o.append(f'<g id="ears"><g id="ear_left_group" transform="rotate({-e} 410 330)">'+P('ear_left')+P('ear_left_ring')+P('ear_left_inner')+
             f'</g><g id="ear_right_group" transform="rotate({e} 785 330)">'+P('ear_right')+P('ear_right_ring')+P('ear_right_inner')+'</g></g>')
    o.append('<g id="head">'+P('head_shape')+P('head_stripes')+P('cheek_left')+P('cheek_right')+'</g>')
    bo=m.get('blush',1)
    o.append('<g id="muzzle">'+P('muzzle_shape')+P('blush_left',f'opacity="{bo}"')+P('blush_right',f'opacity="{bo}"')+P('nose')+'</g>')
    if up:
        SL,SR=((350,885),(845,885)) if m.get('arms')=='hug' else ((392,852),(803,852))
        PL,PR=m['paws_to']
        tl=tr=None
        o.append(m.get('prop',''))
        o.append('<g id="arms_up">'+proc_arm('arm_left',SL,PL)+('' if one else proc_arm('arm_right',SR,PR,True))+'</g>')
    # eyes
    ey=m['eyes']
    if ey=='open': eyes=P('eye_left_iris')+P('eye_left_highlights')+P('eye_right_iris')+P('eye_right_highlights')
    elif ey=='tired':
        lid='M326 520 Q418 482 510 520 L510 430 L326 430 Z'; ln='M336 516 Q418 482 500 516'
        eyes=(P('eye_left_iris')+P('eye_left_highlights')+P('eye_right_iris')+P('eye_right_highlights')
              +f'<path id="eyelid_left" d="{lid}" fill="#FD9126"/>'+S(ln,9,E,'eyelid_line_left')
              +f'<path id="eyelid_right" d="{mx(lid)}" fill="#FD9126"/>'+S(mx(ln),9,E,'eyelid_line_right'))
    else:
        d,lash={'squeeze':('M395 495 L468 530 L395 565',None),'happy':('M382 548 Q430 496 478 548','M372 540 L352 528'),
                'sleep':('M382 522 Q430 568 478 522','M380 526 L360 538')}[ey]
        eyes=S(d,13,E,'eye_left_closed')+S(mx(d),13,E,'eye_right_closed')+(S(lash,8,E,'eye_left_lash')+S(mx(lash),8,E,'eye_right_lash') if lash else '')
    o.append('<g id="eyes">'+eyes+'</g>')
    if m.get('brow'):
        l=m['brow']; o.append('<g id="eyebrows">'+S(l,13,BR,'eyebrow_left')+S(mx(l),13,BR,'eyebrow_right')+'</g>')
    else:
        o.append('<g id="eyebrows" opacity="0">'+S('M385 420 Q428 410 470 420',13,BR,'eyebrow_left')+S(mx('M385 420 Q428 410 470 420'),13,BR,'eyebrow_right')+'</g>')
    o.append('<g id="mouth">'+m.get('mouth',P('mouth_line'))+'</g>')
    t,al,ar,sc=m.get('leaf',(0,0,0,1)); col=m.get('leafcol')
    lf=(f'<g id="leaf" transform="rotate({t} 600 185)">'+P('leaf_stem')
        +f'<g id="leaf_left_group" transform="rotate({-al} 598 110) translate(598 110) scale({sc}) translate(-598 -110)">'+P('leaf_left')+P('leaf_left_shadow')+'</g>'
        +f'<g id="leaf_right_group" transform="rotate({ar} 602 110) translate(602 110) scale({sc}) translate(-602 -110)">'+P('leaf_right')+P('leaf_right_shadow')+'</g></g>')
    if col: lf=recolor(recolor(lf,'#97BE1A',col[0]),'#7BA20C',col[1])
    o.append(lf)
    if m.get('extras'): o.append('<g id="extras">'+m['extras']+'</g>')
    return ''.join(o)
DROP='<g id="sweat_drop"><path d="M965 215 C895 330 880 390 965 418 C1050 390 1035 330 965 215 Z" fill="#8FCBEF" stroke="#5FA8D8" stroke-width="6" stroke-linejoin="round"/><ellipse cx="940" cy="355" rx="13" ry="26" fill="#FFFFFF" opacity="0.85"/></g>'
moods=[
 ('no_pain','Нет боли',dict(eyes='open')),
 ('light','Лёгкая боль',dict(eyes='open',brow='M385 422 Q428 404 470 412',mouth=S('M567 630 Q597 621 628 630',9,E,'mouth_line'),ear=6,leaf=(2,12,12,1))),
 ('medium','Средняя боль',dict(arms='head_one',paws_to=((215,505),None),eyes='tired',brow='M385 430 Q428 400 470 398',mouth=S('M545 640 Q568 612 597 636 Q626 660 650 630',11,E,'mouth_line'),ear=14,
     leaf=(5,30,32,0.96),leafcol=('#AEBF3C','#8FA125'),blush=0.8,extras=DROP)),
 ('strong','Сильная боль',dict(arms='head',paws_to=((215,505),(980,505)),eyes='squeeze',brow='M380 412 Q430 425 478 452',ear=28,leaf=(8,58,62,0.88),leafcol=('#C9AE45','#A3842C'),blush=0.45,
     mouth='<path id="mouth_open" d="M560 646 Q597 604 634 646 Q597 662 560 646 Z" fill="#6B2A1E" stroke="#411E0A" stroke-width="7" stroke-linejoin="round"/>',
     extras=DROP+S('M1040 200 L1075 165 M1060 245 L1105 235 M995 160 L1005 118',11,'#E87014','pain_lines'))),
 ('pill','Выпил таблетку',dict(eyes='happy',leaf=(0,-8,-8,1.03),arms='hug',paws_to=((470,975),(735,955)),
     prop='<g id="pill" transform="rotate(-7 600 985)"><path id="pill_red" d="M600 900 L455 900 A85 85 0 0 0 455 1070 L600 1070 Z" fill="#E53935"/><path id="pill_white" d="M600 900 L745 900 A85 85 0 0 1 745 1070 L600 1070 Z" fill="#FFFFFF"/><rect id="pill_outline" x="370" y="900" width="460" height="170" rx="85" fill="none" stroke="#C9BDB6" stroke-width="6"/><path id="pill_shine" d="M420 935 Q470 918 540 920" stroke="#FFFFFF" stroke-width="16" stroke-linecap="round" fill="none" opacity="0.7"/><path id="pill_seam" d="M600 903 L600 1067" stroke="#C9BDB6" stroke-width="5"/></g>',
     extras='<path id="sparkle_right" d="M1010 380 L1018 400 L1038 408 L1018 416 L1010 436 L1002 416 L982 408 L1002 400 Z" fill="#FFD66B"/><path id="sparkle_left" d="M175 430 L181 444 L195 450 L181 456 L175 470 L169 456 L155 450 L169 444 Z" fill="#FFD66B"/><path id="sparkle_pill" d="M820 840 L826 856 L842 862 L826 868 L820 884 L814 868 L798 862 L814 856 Z" fill="#FFD66B"/>')),
 ('sleep','Сон',dict(eyes='sleep',brow='M385 424 Q428 418 470 424',ear=10,leaf=(-5,22,14,1),
     mouth='<ellipse id="mouth_open" cx="597" cy="630" rx="11" ry="14" fill="#6B2A1E"/><g id="drool"><path d="M607 640 C622 670 628 692 614 708 C600 720 583 710 587 690 C591 672 599 656 607 640 Z" fill="#A9DDF5"/><ellipse cx="600" cy="692" rx="5" ry="8" fill="#FFFFFF" opacity="0.8"/></g>',
     extras='<g id="zzz">'+S('M870 150 L990 150 L870 270 L990 270',24,'#7F98C2','z_big')+S('M1010 55 L1090 55 L1010 135 L1090 135',18,'#7F98C2','z_medium')+S('M1080 -40 L1120 -40 L1080 0 L1120 0',12,'#7F98C2','z_small')+'</g>')),
]
import os
os.makedirs(os.path.join(OUT,'moods'),exist_ok=True)
allg=[]; W=520
for i,(k,ru,m) in enumerate(moods):
    body=build(m)
    svg=f'<svg xmlns="http://www.w3.org/2000/svg" width="520" height="675" {VB}>{body}</svg>'
    open(os.path.join(OUT,'moods',f'tiger-{k}.svg'),'w').write(svg)
    allg.append(f'<g id="Mood / {k}" transform="translate({i*1100},0)">{body}</g>')
sheet=f'<svg xmlns="http://www.w3.org/2000/svg" width="{6*550}" height="645" viewBox="80 -60 {6*1100} 1350">'+''.join(allg)+'</svg>'
open(os.path.join(OUT,'moods','tiger-all-moods.svg'),'w').write(sheet)
cairosvg.svg2png(bytestring=sheet.encode(),write_to=os.path.join(OUT,'moods-preview.png'),output_width=2400,background_color='white')

