import re
root='/home/claude/microsoft/windows-rs/crates/libs/windows/src/Windows/'
L=[("Media/Control/mod.rs","IGlobalSystemMediaTransportControlsSessionManagerStatics IGlobalSystemMediaTransportControlsSessionManager IGlobalSystemMediaTransportControlsSession IGlobalSystemMediaTransportControlsSessionMediaProperties IGlobalSystemMediaTransportControlsSessionTimelineProperties IGlobalSystemMediaTransportControlsSessionPlaybackInfo IGlobalSystemMediaTransportControlsSessionPlaybackControls"),
("UI/Notifications/Management/mod.rs","IUserNotificationListenerStatics IUserNotificationListener"),
("UI/Notifications/mod.rs","IUserNotification INotification INotificationVisual INotificationBinding IAdaptiveNotificationText"),
("ApplicationModel/mod.rs","IAppInfo IAppDisplayInfo"),
("Storage/Streams/mod.rs","IRandomAccessStreamReference"),
("Win32/Media/Audio/mod.rs","IMMDeviceEnumerator IMMDevice IAudioSessionManager2 IAudioSessionEnumerator IAudioSessionControl2 ISimpleAudioVolume IAudioClient IAudioCaptureClient"),
("Win32/Media/Audio/Endpoints/mod.rs","IAudioMeterInformation IAudioEndpointVolume"),
("Win32/UI/Accessibility/mod.rs","IUIAutomation IUIAutomationElement IUIAutomationElementArray IUIAutomationInvokePattern IUIAutomationTreeWalker IUIAutomationRangeValuePattern IUIAutomationValuePattern")]
out=["// Code generated from microsoft/windows-rs metadata. DO NOT EDIT.","package winapi","const ("]
iids=[]
for p,ns in L:
    s=open(root+p).read()
    for n in ns.split():
        m=re.search(r'define_(?:winrt_)?interface!\(\s*%s,\s*%s_Vtbl,\s*0x([0-9a-f_]+)'%(n,n),s)
        iid=m.group(1).replace('_','').zfill(32)
        sh=n.replace('IGlobalSystemMediaTransportControls','GSMTC')
        iids.append((sh,iid))
        def fields(n):
            b=re.search(r'pub struct %s_Vtbl\s*\{(.*?)\n\}'%n,s,re.S).group(1)
            f=re.findall(r'^\s*(?:pub )?(\w+): ?(.*)$',b,re.M)
            base=f[0][1]
            assert f[0][0]=='base__',f[0]
            if 'IInspectable' in base: st=6
            elif 'IUnknown_Vtbl' in base: st=3
            else: st=fields(re.match(r'(?:super::)*(\w+)_Vtbl',base).group(1))[0]
            names=[]
            for a,_ in f[1:]:
                if a not in names: names.append(a)
            return st+len(names),st,[(a,_) for a,_ in f[1:]]
        _,i,ff=fields(n); f=[None]+ff
        seen=set()
        for a,_ in f[1:]:
            if a in seen: continue
            seen.add(a)
            out.append(f"\t{sh}_{a} = {i}"); i+=1
out.append(")")
out.append("var (")
for n,i in iids:
    d=bytes.fromhex(i)
    out.append("\tIID_%s = GUID{0x%s, 0x%s, 0x%s, [8]byte{%s}}"%(n,i[:8],i[8:12],i[12:16],",".join("0x%02x"%x for x in d[8:])))
out.append(")")
open('vt_windows.go','w').write("\n".join(out)+"\n")
