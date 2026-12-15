#!/usr/bin/env python3
"""Generate/check the three README capability tables from embedded data (no network)."""
import argparse,json,pathlib,re,sys
ROOT=pathlib.Path(__file__).resolve().parents[1]
C=json.loads((ROOT/'presets/model-catalog.json').read_text())
P=json.loads((ROOT/'presets/model-policy.json').read_text())
Q=json.loads((ROOT/'presets/context-policy.json').read_text())
A='<!-- MODEL-CATALOG:BEGIN -->'; B='<!-- MODEL-CATALOG:END -->'
langs=[('README.md','## Model and Claude Code update notices','## Model capabilities by preset','Preset','Model ID','Context','Max input','Max output','Configured context','Auto-compact','Evidence','Source','unknown','dynamic','No fixed model; depends on selection.', 'The table is generated from the embedded model catalog and policy. Provider-published K/M units are retained; exact token counts are shown only when documented. Reference values are not revalidated against the exact plan. No account entitlement or inference test. Max output shares the context budget. Model modalities, conditional eligibility and review dates are available in `mdlgo models PRESET`. The configured context/compact columns describe the preset default policy, not every alternate model. Unknown is not zero. A manually installed signed metadata overlay affects display only and is not reflected in these static tables.'),('README.zh-TW.md','## 模型與 Claude Code 更新通知','## 各供應商與模型規格','模板','模型 ID','上下文','最大輸入','最大輸出','配置 Context','自動壓縮','證據','來源','未知','動態','未指定固定模型，依選擇而定。','下表由內建模型目錄及模型政策自動產生，K/M 沿用供應商公告單位；只有官方明示時才記錄精確 Token 數。參考值尚未重新核對指定套餐，不代表帳號權益或推理驗證。最大輸出與輸入共用上下文預算。`mdlgo models PRESET` 可查看輸入模態、套餐限制及核對日期。配置 Context／自動壓縮為模板預設政策，非每個替代模型的實際配置。未知不代表零。手動安裝的簽章規格僅影響 CLI 顯示，不反映在靜態文件。'),('README.zh-CN.md','## 模型与 Claude Code 更新通知','## 各供应商与模型规格','模板','模型 ID','上下文','最大输入','最大输出','配置 Context','自动压缩','证据','来源','未知','动态','未指定固定模型，取决于所选模型。','下表由内置模型目录及模型策略自动生成，K/M 沿用供应商公告单位；仅在官方明确提供时记录精确 Token 数。参考值尚未重新核对指定套餐，不代表账号权益或推理验证。最大输出与输入共用上下文预算。`mdlgo models PRESET` 可查看输入模态、套餐限制及核对日期。配置 Context／自动压缩为模板默认策略，并非每个替代模型的实际配置。未知不代表零。手动安装的签名规格仅影响 CLI 显示，不反映在静态文档中。')]
def limit(m,label,exact,k,unknown,dynamic,lang):
    v=m.get(label) or (str(m[exact]) if m.get(exact) else '') or (str(m[k])+'K' if m.get(k) else '') or 'unknown'
    v=v.replace('unknown',unknown).replace('dynamic',dynamic)
    if lang!='README.md':v=v.replace('(reference)','（參考）' if 'TW' in lang else '（参考）').replace('(model spec)','（模型規格）' if 'TW' in lang else '（模型规格）').replace(' / up to ','／最高 ')
    return v

def section(l):
    file,anchor,title,*r=l; headers=r[:9]; unknown,dynamic,nofixed,intro=r[9:]
    extra={'README.md':['Provider standard','Context modes','Context policy'], 'README.zh-TW.md':['供應商標準窗口','上下文模式','切換政策'], 'README.zh-CN.md':['供应商标准窗口','上下文模式','切换策略']}[file]
    headers=headers[:3]+extra[:2]+headers[3:]+extra[2:]
    lines=[A,title,'',intro,'','| '+' | '.join(headers)+' |','| '+' | '.join(['---']*len(headers))+' |']
    for id,entry in C.items():
        pol=P[id]; rows=entry.get('Models') or []
        for m in rows or [{}]:
            ctx=limit(m,'ContextLabel','ContextTokens','ContextK',unknown,dynamic,file); inp=limit(m,'InputLabel','MaxInputTokens','',unknown,dynamic,file); out=limit(m,'OutputLabel','MaxOutputTokens','OutputK',unknown,dynamic,file)
            url=m.get('SourceURL',''); source='[doc]('+url+')' if url else '—'; evidence=m.get('Evidence','—');
            if m.get('Checked'):evidence+=' '+m['Checked']
            q=Q.get(id,{}).get(m.get('ID',''),{})
            standard=str(q.get('default_context') or m.get('StandardContextTokens') or '—')
            modes=[]
            if q:
                if q.get('matched_pair'): modes=['default','max','256k','1m']
                else:
                    modes=['default','max']+[x+'k' for x in ['128','200','256','512'] if int(x)*1000<=q['local_ceiling']]
                    if q.get('extended_context'):modes.append('1m')
            policy='[doc]('+q['source']+')' if q else '—'
            cells=['`'+id+'`','`'+m['ID']+'`' if m else nofixed,ctx,standard,', '.join(modes) or '—',inp,out,str(pol.get('context') or '—'),str(pol.get('compact') or '—'),evidence,source,policy];lines.append('| '+' | '.join(x.replace('|','\\|') for x in cells)+' |')
    lines.extend(['',B,'']);return '\n'.join(lines)

def main():
    ap=argparse.ArgumentParser();ap.add_argument('--check',action='store_true');a=ap.parse_args();bad=[]
    for l in langs:
        f=ROOT/l[0]; old=f.read_text();new=section(l)
        if A in old and B in old: expected=re.sub(re.escape(A)+r'.*?'+re.escape(B)+r'\n?',lambda _:new,old,flags=re.S)
        else: expected=old.replace(l[1],new+'\n'+l[1],1)
        if old!=expected:
            if a.check:bad.append(l[0])
            else:f.write_text(expected)
    if bad:raise SystemExit('Catalog documentation drift: '+', '.join(bad))
    print('PASS: three README model tables synchronized')
if __name__=='__main__':main()
