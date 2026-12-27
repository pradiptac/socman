/** What the app says when the web screens cannot. The Hindi, Kannada and Marathi have to be read by native speakers. */
const en = {
  noConnection: "No connection",
  noConnectionHint: "CommunityOS needs the internet. Check Wi-Fi or mobile data, and try again.",
  noAnswer: "CommunityOS does not answer",
  noAnswerHint: "This is not your phone. Try again in a few minutes.",
  tryAgain: "Try again",
  cannotOpen: "This phone has no app that can open it.",
  urgent: "Urgent: visitors who wait, alarms",
  usual: "Everything else",
  lockTitle: "Lock this phone to the gate",
  lockHint:
    "Guards can then use only this app. Choose a code with which the supervisor opens the phone. Write it down in a safe place: without it, the phone has to be emptied.",
  code: "Code, 6 to 12 digits",
  codeAgain: "The same code again",
  codeShort: "Enter 6 to 12 digits.",
  codeDiffers: "The two codes are not the same.",
  lock: "Lock the phone",
  leaveTitle: "Open the phone",
  leaveHint:
    "For the supervisor. The settings of the phone open. It locks again when you come back.",
  leave: "Open the settings",
  release: "Stop locking this phone",
  releaseHint:
    "The phone becomes an ordinary one again. To lock it later, it has to be emptied first.",
  wrongCode: "This is not the code.",
  wait: "Too many wrong codes. Try again in 5 minutes.",
  back: "Back",
  failed: "That did not work. Try again.",
};
export type Words = typeof en;

const hi: Words = {
  noConnection: "कनेक्शन नहीं है",
  noConnectionHint: "CommunityOS को इंटरनेट चाहिए। वाई-फ़ाई या मोबाइल डेटा देखें और फिर से कोशिश करें।",
  noAnswer: "CommunityOS जवाब नहीं दे रहा है",
  noAnswerHint: "गड़बड़ी आपके फ़ोन में नहीं है। कुछ मिनट बाद फिर से कोशिश करें।",
  tryAgain: "फिर से कोशिश करें",
  cannotOpen: "इस फ़ोन में इसे खोलने वाला कोई ऐप नहीं है।",
  urgent: "ज़रूरी: इंतज़ार करते आगंतुक, अलार्म",
  usual: "बाकी सब",
  lockTitle: "इस फ़ोन को गेट के लिए लॉक करें",
  lockHint:
    "इसके बाद गार्ड केवल यही ऐप इस्तेमाल कर सकेंगे। एक कोड चुनें, जिससे सुपरवाइज़र फ़ोन खोल सके। उसे सुरक्षित जगह लिख लें: कोड के बिना फ़ोन का सारा डेटा मिटाना पड़ेगा।",
  code: "कोड, 6 से 12 अंक",
  codeAgain: "वही कोड फिर से",
  codeShort: "6 से 12 अंक डालें।",
  codeDiffers: "दोनों कोड एक जैसे नहीं हैं।",
  lock: "फ़ोन लॉक करें",
  leaveTitle: "फ़ोन खोलें",
  leaveHint: "सुपरवाइज़र के लिए। फ़ोन की सेटिंग खुलेगी। वापस आने पर फ़ोन फिर से लॉक हो जाएगा।",
  leave: "सेटिंग खोलें",
  release: "इस फ़ोन को लॉक करना बंद करें",
  releaseHint: "फ़ोन फिर से साधारण फ़ोन बन जाएगा। बाद में लॉक करने के लिए पहले उसका सारा डेटा मिटाना होगा।",
  wrongCode: "यह सही कोड नहीं है।",
  wait: "कई बार गलत कोड डाला गया। 5 मिनट बाद फिर से कोशिश करें।",
  back: "वापस",
  failed: "यह नहीं हो पाया। फिर से कोशिश करें।",
};

const kn: Words = {
  noConnection: "ಸಂಪರ್ಕ ಇಲ್ಲ",
  noConnectionHint: "CommunityOS ಗೆ ಇಂಟರ್ನೆಟ್ ಬೇಕು. ವೈ-ಫೈ ಅಥವಾ ಮೊಬೈಲ್ ಡೇಟಾ ಪರಿಶೀಲಿಸಿ, ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  noAnswer: "CommunityOS ಉತ್ತರಿಸುತ್ತಿಲ್ಲ",
  noAnswerHint: "ತೊಂದರೆ ನಿಮ್ಮ ಫೋನ್‌ನಲ್ಲಿ ಇಲ್ಲ. ಕೆಲವು ನಿಮಿಷಗಳ ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  tryAgain: "ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ",
  cannotOpen: "ಇದನ್ನು ತೆರೆಯುವ ಆ್ಯಪ್ ಈ ಫೋನ್‌ನಲ್ಲಿ ಇಲ್ಲ.",
  urgent: "ತುರ್ತು: ಕಾಯುತ್ತಿರುವ ಸಂದರ್ಶಕರು, ಅಲಾರಂಗಳು",
  usual: "ಉಳಿದ ಎಲ್ಲವೂ",
  lockTitle: "ಈ ಫೋನ್ ಅನ್ನು ಗೇಟ್‌ಗಾಗಿ ಲಾಕ್ ಮಾಡಿ",
  lockHint:
    "ನಂತರ ಗಾರ್ಡ್‌ಗಳು ಈ ಆ್ಯಪ್ ಮಾತ್ರ ಬಳಸಬಹುದು. ಮೇಲ್ವಿಚಾರಕರು ಫೋನ್ ತೆರೆಯಲು ಒಂದು ಕೋಡ್ ಆಯ್ಕೆ ಮಾಡಿ. ಅದನ್ನು ಸುರಕ್ಷಿತ ಜಾಗದಲ್ಲಿ ಬರೆದಿಡಿ: ಕೋಡ್ ಇಲ್ಲದಿದ್ದರೆ ಫೋನ್‌ನ ಎಲ್ಲಾ ಡೇಟಾ ಅಳಿಸಬೇಕಾಗುತ್ತದೆ.",
  code: "ಕೋಡ್, 6 ರಿಂದ 12 ಅಂಕಿಗಳು",
  codeAgain: "ಅದೇ ಕೋಡ್ ಮತ್ತೊಮ್ಮೆ",
  codeShort: "6 ರಿಂದ 12 ಅಂಕಿಗಳನ್ನು ನಮೂದಿಸಿ.",
  codeDiffers: "ಎರಡು ಕೋಡ್‌ಗಳು ಒಂದೇ ಆಗಿಲ್ಲ.",
  lock: "ಫೋನ್ ಲಾಕ್ ಮಾಡಿ",
  leaveTitle: "ಫೋನ್ ತೆರೆಯಿರಿ",
  leaveHint: "ಮೇಲ್ವಿಚಾರಕರಿಗಾಗಿ. ಫೋನ್‌ನ ಸೆಟ್ಟಿಂಗ್‌ಗಳು ತೆರೆಯುತ್ತವೆ. ನೀವು ಹಿಂತಿರುಗಿದಾಗ ಅದು ಮತ್ತೆ ಲಾಕ್ ಆಗುತ್ತದೆ.",
  leave: "ಸೆಟ್ಟಿಂಗ್‌ಗಳನ್ನು ತೆರೆಯಿರಿ",
  release: "ಈ ಫೋನ್ ಲಾಕ್ ಮಾಡುವುದನ್ನು ನಿಲ್ಲಿಸಿ",
  releaseHint: "ಫೋನ್ ಮತ್ತೆ ಸಾಮಾನ್ಯ ಫೋನ್ ಆಗುತ್ತದೆ. ನಂತರ ಲಾಕ್ ಮಾಡಲು ಮೊದಲು ಅದರ ಎಲ್ಲಾ ಡೇಟಾ ಅಳಿಸಬೇಕು.",
  wrongCode: "ಇದು ಸರಿಯಾದ ಕೋಡ್ ಅಲ್ಲ.",
  wait: "ಹಲವು ಬಾರಿ ತಪ್ಪು ಕೋಡ್ ನೀಡಲಾಗಿದೆ. 5 ನಿಮಿಷಗಳ ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  back: "ಹಿಂದೆ",
  failed: "ಅದು ಆಗಲಿಲ್ಲ. ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
};

const mr: Words = {
  noConnection: "कनेक्शन नाही",
  noConnectionHint: "CommunityOS ला इंटरनेट लागते. वाय-फाय किंवा मोबाइल डेटा तपासा आणि पुन्हा प्रयत्न करा.",
  noAnswer: "CommunityOS उत्तर देत नाही",
  noAnswerHint: "अडचण तुमच्या फोनमध्ये नाही. काही मिनिटांनी पुन्हा प्रयत्न करा.",
  tryAgain: "पुन्हा प्रयत्न करा",
  cannotOpen: "हे उघडणारे अॅप या फोनमध्ये नाही.",
  urgent: "तातडीचे: थांबलेले पाहुणे, अलार्म",
  usual: "बाकी सर्व",
  lockTitle: "हा फोन गेटसाठी लॉक करा",
  lockHint:
    "त्यानंतर गार्ड फक्त हेच अॅप वापरू शकतील. पर्यवेक्षक फोन उघडू शकेल असा कोड निवडा. तो सुरक्षित ठिकाणी लिहून ठेवा: कोडशिवाय फोनमधील सर्व डेटा पुसावा लागेल.",
  code: "कोड, 6 ते 12 अंक",
  codeAgain: "तोच कोड पुन्हा",
  codeShort: "6 ते 12 अंक टाका.",
  codeDiffers: "दोन्ही कोड सारखे नाहीत.",
  lock: "फोन लॉक करा",
  leaveTitle: "फोन उघडा",
  leaveHint: "पर्यवेक्षकासाठी. फोनच्या सेटिंग्ज उघडतील. तुम्ही परत आल्यावर फोन पुन्हा लॉक होईल.",
  leave: "सेटिंग्ज उघडा",
  release: "हा फोन लॉक करणे थांबवा",
  releaseHint: "फोन पुन्हा साधा फोन होईल. नंतर लॉक करण्यासाठी आधी त्यातील सर्व डेटा पुसावा लागेल.",
  wrongCode: "हा योग्य कोड नाही.",
  wait: "अनेक वेळा चुकीचा कोड टाकला. 5 मिनिटांनी पुन्हा प्रयत्न करा.",
  back: "मागे",
  failed: "ते झाले नाही. पुन्हा प्रयत्न करा.",
};

export const all: Record<string, Words> = { en, hi, kn, mr };

/** The first language of the phone that we speak. */
export const choose = (wanted: (string | null)[]): Words =>
  wanted.map((one) => (one && Object.hasOwn(all, one) ? all[one] : undefined)).find(Boolean) ?? en;
