# صوتي — ملصقات صوتية للواتساب

## كيف بيشتغل
1. الموقع (`index.html`) بيسجّل الصوت ويقصّه ويحط المؤثر، وبيرسم ملصق 512×512 بيتحرك مع الصوت، وبيطلّعه فيديو قصير.
2. الموقع بيبعت الفيديو للبوت (`bot/`).
3. البوت بيحوّله بـ ffmpeg لـ **WebP متحرك (أقل من 1MB) + صوت Ogg/Opus**، وبيبعته للغروب كـ **ملصق صوتي** (`StickerMessage` ومعه `audioMessage`).
4. المستخدم بيحفظ الملصق من الغروب (إضافة للمفضلة) وبيضل الصوت معه.

ليش بوت؟ لأن الصوت مش جوّا ملف الملصق، هو مرفق بنفس الرسالة. عشان هيك الاستيراد من المعرض بيطلّع الملصق بلا صوت.

## التشغيل
### البوت على Railway (الأسهل)
1. railway.com ← New Project ← Deploy from GitHub repo ← `sawti-sound-sticker`.
2. Settings ← **Root Directory** = `bot`.
3. Variables:
   - `ADMIN_KEY` = كلمة سر طويلة من عندك
   - `ALLOW_ORIGIN` = `https://0ahmad0.github.io`
   - `TRUST_PROXY` = `1`
4. اعمل **Volume** واربطه على `/data`، مشان جلسة الواتساب ما تروح مع كل تحديث.
5. Settings ← Networking ← **Generate Domain**.
6. افتح `https://الدومين/setup?key=ADMIN_KEY` وامسح الـ QR من واتساب **رقم البوت** (الأجهزة المرتبطة ← ربط جهاز).
7. بعد الربط نفس الصفحة بتعرضلك غروبات البوت. انسخ الـ JID وحطه بمتغير `GROUP_JID`.

### البوت على VPS
    cd bot && docker build -t sawti-bot .
    docker run -d --restart=always -p 8080:8080 -v sawti-data:/data -e ADMIN_KEY=... -e ALLOW_ORIGIN=https://0ahmad0.github.io sawti-bot

وبعدين نفس الخطوة 6 و7 عن طريق `http://IP:8080/setup?key=...`. وبتقدر كمان تشوف الـ QR بـ `docker logs`.

| المتغير | معناه |
|---|---|
| `ADMIN_KEY` | كلمة سر صفحة `/setup` (بدونها الصفحة مقفولة) |
| `GROUP_JID` | الغروب اللي بينزل فيه الملصق |
| `ALLOW_ORIGIN` | دومين موقعك (CORS) |
| `PORT` | الافتراضي 8080 |
| `TRUST_PROXY` | `1` إذا كان ورا بروكسي |

### الموقع
بأول السكربت بـ `index.html` عبّي:

    const BOT_URL='https://bot.yourdomain.com', GROUP_LINK='https://chat.whatsapp.com/XXXX';

وارفع المجلد على Vercel أو Netlify (بدون مجلد `bot`).

## تنبيهات
- whatsmeow مكتبة **غير رسمية**. استعمل رقم مخصص للبوت، لأن الرقم ممكن ينحظر.
- أي حدا بيقدر يبعت للغروب من الموقع، فخلي الغروب «المشرفين بس بيكتبوا» وخلي البوت مشرف. وفي حد مدمج: ملصق وحد كل 20 ثانية لكل IP.
- غروب الواتساب حده 1024 عضو. لما يمتلي اعمل غروب تاني وغيّر `GROUP_JID` و`GROUP_LINK`.
