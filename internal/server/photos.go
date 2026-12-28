package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

const (
	profilePhotoMaxFile      = 5 << 20
	profilePhotoQuota        = 20 << 20
	profilePhotoMaxWidth     = 2000
	profilePhotoMaxHeight    = 2000
	profilePhotoPerPage      = 24
	profilePhotoAdminAccess  = 1000
	profilePhotoCommentLimit = 600
)

type profilePhotoView struct {
	store.ProfilePhoto
	ImageURL    string
	LinkURL     string
	RatingText  string
	CreatedText string
}

type profilePhotoCommentView struct {
	store.ProfilePhotoComment
	TimeText  string
	CanDelete bool
	IsOwn     bool
}

type photoTargetView struct {
	ID         int64
	Nick       string
	GalleryURL string
}

func profilePhotoViewFromStore(photo store.ProfilePhoto) profilePhotoView {
	rating := "—"
	if photo.VoteUsers > 0 {
		rating = fmt.Sprintf("%.1f", float64(photo.VoteScore)/float64(photo.VoteUsers))
	}
	return profilePhotoView{
		ProfilePhoto: photo,
		ImageURL:     fmt.Sprintf("/media/photo/%d", photo.ID),
		LinkURL:      fmt.Sprintf("/photo?id=%d", photo.ID),
		RatingText:   rating,
		CreatedText:  time.Unix(photo.CreatedAt, 0).Format("02.01.2006"),
	}
}

func profilePhotoViews(photos []store.ProfilePhoto) []profilePhotoView {
	views := make([]profilePhotoView, 0, len(photos))
	for _, photo := range photos {
		views = append(views, profilePhotoViewFromStore(photo))
	}
	return views
}

func photoTargetFromUser(user *store.User) photoTargetView {
	return photoTargetView{
		ID: user.ID, Nick: user.Nick,
		GalleryURL: "/photos?nick=" + url.QueryEscape(user.Nick),
	}
}

func (s *Server) canUsePhotoAdmin(user *store.User) bool {
	return user != nil && s.userAccess(user) >= profilePhotoAdminAccess
}

func (s *Server) canUploadPhotoFor(user *store.User, targetID int64) bool {
	return user != nil && (user.ID == targetID || s.canUsePhotoAdmin(user))
}

func parsePhotoID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("bad photo id")
	}
	return id, nil
}

func photoPageURL(sortName string, page int) string {
	values := url.Values{}
	if sortName != "" && sortName != "all" {
		values.Set("sort", sortName)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if encoded := values.Encode(); encoded != "" {
		return "/photos?" + encoded
	}
	return "/photos"
}

func newPhotoPager(sortName string, page, pageSize, total int) adminPager {
	pages := adminPageCount(total, pageSize)
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	pager := adminPager{Page: page, Pages: pages, Total: total}
	if pages <= 1 {
		return pager
	}
	if page > 1 {
		pager.PrevURL = photoPageURL(sortName, page-1)
	}
	if page < pages {
		pager.NextURL = photoPageURL(sortName, page+1)
	}
	seen := map[int]bool{}
	var nums []int
	add := func(n int) {
		if n < 1 || n > pages || seen[n] {
			return
		}
		seen[n] = true
		nums = append(nums, n)
	}
	add(1)
	for n := page - 2; n <= page+2; n++ {
		add(n)
	}
	add(pages)
	sort.Ints(nums)
	prev := 0
	for _, n := range nums {
		if prev != 0 && n > prev+1 {
			pager.Links = append(pager.Links, adminPageLink{Gap: true})
		}
		pager.Links = append(pager.Links, adminPageLink{
			Num: n, URL: photoPageURL(sortName, n), Current: n == page,
		})
		prev = n
	}
	return pager
}

func photoPageBaseData() map[string]any {
	return map[string]any{
		"PhotoMaxFileKB": profilePhotoMaxFile / 1024,
		"PhotoMaxWidth":  profilePhotoMaxWidth,
		"PhotoMaxHeight": profilePhotoMaxHeight,
		"PhotoQuotaMB":   profilePhotoQuota / (1 << 20),
	}
}

func (s *Server) handlePhotos(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	nick := strings.TrimSpace(r.URL.Query().Get("nick"))
	data := photoPageBaseData()
	if nick != "" {
		target, err := s.st.GetUserByNick(r.Context(), nick)
		if errors.Is(err, store.ErrNotFound) {
			s.renderMessage(w, r, http.StatusNotFound, "Фото", "Пользователь не найден.")
			return
		}
		if err != nil {
			s.log.Warn("load photo user", "nick", nick, "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Фото", "Не удалось загрузить пользователя.")
			return
		}
		photos, err := s.st.ListProfilePhotosByUser(r.Context(), target.ID)
		if err != nil {
			s.log.Warn("list user photos", "nick", nick, "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Фото", "Не удалось загрузить фотографии.")
			return
		}
		data["Title"] = "Фото: " + target.Nick
		data["Mode"] = "user"
		data["Target"] = photoTargetFromUser(target)
		data["TargetNick"] = target.Nick
		data["Photos"] = profilePhotoViews(photos)
		data["CanUpload"] = s.canUploadPhotoFor(user, target.ID)
		data["UploadTargetNick"] = target.Nick
		s.render(w, r, http.StatusOK, "photos", data)
		return
	}

	sortName := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))
	switch sortName {
	case "all", "top", "m", "f":
	default:
		sortName = "all"
	}
	page := parseAdminPage(r)
	offset := (page - 1) * profilePhotoPerPage
	photos, total, err := s.st.ListProfilePhotosGallery(r.Context(), sortName, offset, profilePhotoPerPage)
	if err != nil {
		s.log.Warn("list photo gallery", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Фото", "Не удалось загрузить галерею.")
		return
	}
	pages := adminPageCount(total, profilePhotoPerPage)
	if page > pages {
		page = pages
		offset = (page - 1) * profilePhotoPerPage
		photos, total, err = s.st.ListProfilePhotosGallery(r.Context(), sortName, offset, profilePhotoPerPage)
		if err != nil {
			s.log.Warn("list photo gallery page", "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Фото", "Не удалось загрузить галерею.")
			return
		}
	}
	stats, err := s.st.PhotoGalleryStats(r.Context())
	if err != nil {
		s.log.Warn("photo gallery stats", "err", err)
	}
	galleryUsers, err := s.st.ListPhotoGalleryUsers(r.Context())
	if err != nil {
		s.log.Warn("photo gallery users", "err", err)
	}
	data["Title"] = "Фото в анкетах"
	data["Mode"] = "gallery"
	data["Photos"] = profilePhotoViews(photos)
	data["Sort"] = sortName
	data["PhotoStats"] = stats
	data["GalleryUsers"] = galleryUsers
	data["Pager"] = newPhotoPager(sortName, page, profilePhotoPerPage, total)
	s.render(w, r, http.StatusOK, "photos", data)
}

func (s *Server) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы добавить фото.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, profilePhotoMaxFile+(2<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.redirectWithFlash(w, r, "/photos", "error", "Файл больше 5 МБ.")
			return
		}
		s.redirectWithFlash(w, r, "/photos", "error", "Не удалось разобрать форму загрузки.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	target := user
	targetNick := strings.TrimSpace(r.FormValue("nick"))
	if targetNick != "" && !strings.EqualFold(targetNick, user.Nick) {
		if !s.canUsePhotoAdmin(user) {
			s.redirectWithFlash(w, r, "/photos", "error", "Нет прав добавлять фото другому пользователю.")
			return
		}
		got, err := s.st.GetUserByNick(r.Context(), targetNick)
		if errors.Is(err, store.ErrNotFound) {
			s.redirectWithFlash(w, r, "/photos", "error", "Пользователь не найден.")
			return
		}
		if err != nil {
			s.log.Warn("photo upload target", "nick", targetNick, "err", err)
			s.redirectWithFlash(w, r, "/photos", "error", "Не удалось найти пользователя.")
			return
		}
		target = got
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error", "Выберите файл изображения.")
		return
	}
	defer file.Close()
	img, err := readUploadedImage(file, header, profilePhotoMaxFile, profilePhotoMaxWidth, profilePhotoMaxHeight)
	if err != nil {
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error", err.Error())
		return
	}
	used, err := s.st.CountProfilePhotoBytes(r.Context(), target.ID)
	if err != nil {
		s.log.Warn("count photo bytes", "err", err)
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error", "Не удалось проверить размер альбома.")
		return
	}
	if used+img.Size > profilePhotoQuota {
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error",
			fmt.Sprintf("Альбом больше %d МБ.", profilePhotoQuota/(1<<20)))
		return
	}
	filename, err := s.saveMediaFile("photos", "photo", img.Ext, img.Data)
	if err != nil {
		s.log.Error("save profile photo", "err", err)
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error", "Не удалось сохранить файл.")
		return
	}
	profile := domain.LoadProfile(target.ProfileJSON)
	photo := &store.ProfilePhoto{
		UserID: target.ID, Sex: profile.Sex, Filename: filename,
		OriginalName: img.OriginalName, MIME: img.MIME, Size: img.Size,
		Width: img.Width, Height: img.Height,
	}
	if err := s.st.CreateProfilePhoto(r.Context(), photo); err != nil {
		s.removeMediaFile("photos", filename)
		s.log.Error("create profile photo", "err", err)
		s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "error", "Не удалось добавить фото.")
		return
	}
	s.redirectWithFlash(w, r, photoTargetFromUser(target).GalleryURL, "ok", "Фото добавлено.")
}

func (s *Server) handlePhoto(w http.ResponseWriter, r *http.Request) {
	id, err := parsePhotoID(r.URL.Query().Get("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	photo, err := s.st.GetProfilePhoto(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.log.Warn("get photo", "id", id, "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Фото", "Не удалось загрузить фото.")
		return
	}
	if err := s.st.IncrementProfilePhotoViews(r.Context(), id); err != nil {
		s.log.Warn("increment photo views", "id", id, "err", err)
	} else {
		photo.Views++
	}
	comments, err := s.st.ListProfilePhotoComments(r.Context(), id)
	if err != nil {
		s.log.Warn("list photo comments", "id", id, "err", err)
	}
	user := currentUser(r)
	myVote := 0
	if user != nil {
		myVote, err = s.st.GetProfilePhotoVote(r.Context(), id, user.ID)
		if err != nil {
			s.log.Warn("get photo vote", "id", id, "err", err)
		}
	}
	admin := s.canUsePhotoAdmin(user)
	commentViews := make([]profilePhotoCommentView, 0, len(comments))
	for _, comment := range comments {
		ownComment := user != nil && comment.UserID != nil && *comment.UserID == user.ID
		ownerPhoto := user != nil && user.ID == photo.UserID
		commentViews = append(commentViews, profilePhotoCommentView{
			ProfilePhotoComment: comment,
			TimeText:            time.Unix(comment.CreatedAt, 0).Format("02.01.2006 15:04"),
			CanDelete:           admin || ownComment || ownerPhoto,
			IsOwn:               ownComment,
		})
	}
	owner, _ := s.st.GetUserByID(r.Context(), photo.UserID)
	data := photoPageBaseData()
	data["Title"] = "Фото " + photo.Nick
	data["Photo"] = profilePhotoViewFromStore(*photo)
	data["Comments"] = commentViews
	data["MyVote"] = myVote
	data["CanDeletePhoto"] = user != nil && (user.ID == photo.UserID || admin)
	data["CanComment"] = user != nil
	data["CanVote"] = user != nil
	if owner != nil {
		data["PhotoOwner"] = photoTargetFromUser(owner)
	}
	s.render(w, r, http.StatusOK, "photo", data)
}

func (s *Server) handlePhotoVote(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы оценить фото.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Некорректная форма.")
		return
	}
	photoID, err := parsePhotoID(r.PostFormValue("photo_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	mark, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("mark")))
	if err != nil || mark < 1 || mark > 5 {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Оценка должна быть от 1 до 5.")
		return
	}
	voted, err := s.st.VoteProfilePhoto(r.Context(), photoID, user.ID, mark)
	if errors.Is(err, store.ErrNotFound) {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	if err != nil {
		s.log.Warn("vote photo", "id", photoID, "err", err)
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Не удалось сохранить оценку.")
		return
	}
	if !voted {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Вы уже оценивали это фото.")
		return
	}
	s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "ok", "Оценка сохранена.")
}

func (s *Server) handlePhotoComment(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы оставить комментарий.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Некорректная форма.")
		return
	}
	photoID, err := parsePhotoID(r.PostFormValue("photo_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	if _, err := s.st.GetProfilePhoto(r.Context(), photoID); err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	body := strings.TrimSpace(r.PostFormValue("body"))
	if body == "" {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Комментарий пустой.")
		return
	}
	if runeLen(body) > profilePhotoCommentLimit {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error",
			fmt.Sprintf("Комментарий длиннее %d символов.", profilePhotoCommentLimit))
		return
	}
	comment := &store.ProfilePhotoComment{
		PhotoID: photoID, UserID: &user.ID, Nick: user.Nick, Body: body,
	}
	if err := s.st.AddProfilePhotoComment(r.Context(), comment); err != nil {
		s.log.Warn("add photo comment", "id", photoID, "err", err)
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Не удалось добавить комментарий.")
		return
	}
	s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID)+"#comments", "ok", "Комментарий добавлен.")
}

func (s *Server) handlePhotoDelete(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Некорректная форма.")
		return
	}
	photoID, err := parsePhotoID(r.PostFormValue("photo_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	photo, err := s.st.GetProfilePhoto(r.Context(), photoID)
	if errors.Is(err, store.ErrNotFound) {
		s.redirectWithFlash(w, r, "/photos", "error", "Фото не найдено.")
		return
	}
	if err != nil {
		s.log.Warn("get photo for delete", "id", photoID, "err", err)
		s.redirectWithFlash(w, r, "/photos", "error", "Не удалось удалить фото.")
		return
	}
	if !(user.ID == photo.UserID || s.canUsePhotoAdmin(user)) {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Нет прав удалить это фото.")
		return
	}
	if err := s.st.DeleteProfilePhoto(r.Context(), photoID); err != nil {
		s.log.Warn("delete photo", "id", photoID, "err", err)
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", photoID), "error", "Не удалось удалить фото.")
		return
	}
	s.removeMediaFile("photos", photo.Filename)
	s.redirectWithFlash(w, r, "/photos?nick="+url.QueryEscape(photo.Nick), "ok", "Фото удалено.")
}

func (s *Server) handlePhotoCommentDelete(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Некорректная форма.")
		return
	}
	commentID, err := parsePhotoID(r.PostFormValue("comment_id"))
	if err != nil {
		s.redirectWithFlash(w, r, "/photos", "error", "Комментарий не найден.")
		return
	}
	comment, err := s.st.GetProfilePhotoComment(r.Context(), commentID)
	if errors.Is(err, store.ErrNotFound) {
		s.redirectWithFlash(w, r, "/photos", "error", "Комментарий не найден.")
		return
	}
	if err != nil {
		s.log.Warn("get comment for delete", "id", commentID, "err", err)
		s.redirectWithFlash(w, r, "/photos", "error", "Не удалось удалить комментарий.")
		return
	}
	photo, err := s.st.GetProfilePhoto(r.Context(), comment.PhotoID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("get photo for comment delete", "id", comment.PhotoID, "err", err)
	}
	admin := s.canUsePhotoAdmin(user)
	ownComment := comment.UserID != nil && *comment.UserID == user.ID
	ownerPhoto := photo != nil && user.ID == photo.UserID
	if !(admin || ownComment || ownerPhoto) {
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", comment.PhotoID), "error", "Нет прав удалить комментарий.")
		return
	}
	if err := s.st.DeleteProfilePhotoComment(r.Context(), commentID); err != nil {
		s.log.Warn("delete photo comment", "id", commentID, "err", err)
		s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", comment.PhotoID), "error", "Не удалось удалить комментарий.")
		return
	}
	s.redirectWithFlash(w, r, fmt.Sprintf("/photo?id=%d", comment.PhotoID)+"#comments", "ok", "Комментарий удалён.")
}

func (s *Server) handlePhotoMedia(w http.ResponseWriter, r *http.Request) {
	id, err := parsePhotoID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	photo, err := s.st.GetProfilePhoto(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.serveMediaImage(w, r, "photos", photo.Filename, photo.MIME)
}
