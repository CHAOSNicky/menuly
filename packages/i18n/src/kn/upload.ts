import type { upload as english } from "../en/upload";

export const upload: Record<keyof typeof english, string> = {
  "upload.uploading": "ಅಪ್‌ಲೋಡ್ ಆಗುತ್ತಿದೆ…",
  "upload.checking": "ಫೈಲ್ ಪರಿಶೀಲಿಸಲಾಗುತ್ತಿದೆ…",
  "upload.still_checking": "ಫೈಲ್ ಇನ್ನೂ ಪರಿಶೀಲನೆಯಲ್ಲಿದೆ. ಕೆಲವು ನಿಮಿಷ ಬೇಕಾಗಬಹುದು.",
  "upload.try_again": "ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ",
  "upload.error.failed": "ಅಪ್‌ಲೋಡ್ ವಿಫಲವಾಯಿತು.",
  "upload.error.heic":
    "ಈ ಫೋಟೋ ಫಾರ್ಮ್ಯಾಟ್ ಬೆಂಬಲಿತವಾಗಿಲ್ಲ. ನಿಮ್ಮ iPhone ನಿಂದ ಇದನ್ನು ಅಪ್‌ಲೋಡ್ ಮಾಡಿ, ಅಥವಾ ಮೊದಲು ಇದನ್ನು JPEG ಆಗಿ ಸೇವ್ ಮಾಡಿ.",
  "upload.error.too_large": "ಫೈಲ್ 25 MB ಗಿಂತ ದೊಡ್ಡದಾಗಿದೆ.",
  "upload.error.wrong_type": "JPEG, PNG ಅಥವಾ WebP ಚಿತ್ರ ಆಯ್ಕೆಮಾಡಿ.",
  "upload.error.too_many_pixels": "ಚಿತ್ರ ತುಂಬಾ ದೊಡ್ಡದಾಗಿದೆ. ಚಿಕ್ಕದನ್ನು ಆಯ್ಕೆಮಾಡಿ.",
  "upload.error.unreadable": "ಫೈಲ್ ಓದಲಾಗಲಿಲ್ಲ. ಬೇರೆ ಫೈಲ್ ಆಯ್ಕೆಮಾಡಿ.",
  "upload.error.photo_limit": "ಈ ರೆಸ್ಟೋರೆಂಟ್ 24 ಗಂಟೆಗಳಲ್ಲಿ 400 ಫೋಟೋಗಳ ಮಿತಿಯನ್ನು ತಲುಪಿದೆ. ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "upload.error.menu_file_limit":
    "ಈ ರೆಸ್ಟೋರೆಂಟ್ ಕಳೆದ 24 ಗಂಟೆಗಳಲ್ಲಿ 100 ಮೆನು ಫೈಲ್‌ಗಳನ್ನು ಅಪ್‌ಲೋಡ್ ಮಾಡಿದೆ. ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
  "upload.ready": "ಫೈಲ್ ಸಿದ್ಧವಾಗಿದೆ.",
  "upload.error.branding_upload_limit":
    "ಕಳೆದ 24 ಗಂಟೆಗಳಲ್ಲಿ ಈ ರೆಸ್ಟೋರೆಂಟ್ 40 ಲೋಗೋ ಮತ್ತು ಮುಖಪುಟ ಚಿತ್ರಗಳನ್ನು ಅಪ್‌ಲೋಡ್ ಮಾಡಿದೆ. ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.",
};
