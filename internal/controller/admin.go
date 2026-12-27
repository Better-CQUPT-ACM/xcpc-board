package controller

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"xcpc-board/internal/model"
	"xcpc-board/internal/roster"
)

func failure(c *gin.Context, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, model.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, model.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, model.ErrStorage):
		status = http.StatusInternalServerError
	}
	c.AbortWithStatusJSON(status, gin.H{"error": err.Error()})
}

func result(c *gin.Context, v any, err error) {
	if err != nil {
		failure(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (h Controller) List(c *gin.Context) { c.JSON(http.StatusOK, h.Boards.List()) }

func (h Controller) Detail(c *gin.Context) {
	e, err := h.Boards.Event(c.Param("id"))
	if c.Query("summary") == "1" {
		e.LiveLog = nil
	}
	result(c, e, err)
}

func (h Controller) Save(c *gin.Context) {
	var in model.Settings
	if c.ShouldBindJSON(&in) != nil {
		failure(c, errors.New("赛事配置格式不正确"))
		return
	}
	if id := c.Param("id"); id != "" {
		e, err := h.Boards.Update(id, in)
		result(c, e, err)
		return
	}
	e, err := h.Boards.Create(in)
	if err != nil {
		failure(c, err)
		return
	}
	c.JSON(http.StatusCreated, e)
}

func (h Controller) Delete(c *gin.Context) {
	if err := h.Boards.Delete(c.Param("id")); err != nil {
		failure(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h Controller) Sync(c *gin.Context) {
	e, err := h.Boards.Sync(c.Param("id"))
	result(c, e, err)
}

func (h Controller) Template(c *gin.Context) {
	mode := c.DefaultQuery("mode", model.ModeIndividual)
	if mode != model.ModeIndividual && mode != model.ModeTeam {
		failure(c, errors.New("无效的赛事类型"))
		return
	}
	data, err := roster.Table(nil).Workbook(mode)
	if err != nil {
		failure(c, model.ErrStorage)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="roster.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

func upload(c *gin.Context, mode string) (roster.Table, error) {
	header, err := c.FormFile("file")
	if err != nil || header.Size <= 0 || header.Size > roster.MaxBytes || !strings.EqualFold(filepath.Ext(header.Filename), ".xlsx") || len(c.Request.MultipartForm.File["file"]) != 1 {
		return nil, errors.New("请选择一个不超过 5 MB 的 XLSX 文件")
	}
	file, err := header.Open()
	if err != nil {
		return nil, errors.New("无法读取名单文件")
	}
	defer file.Close()
	return roster.Read(file, mode)
}

func (h Controller) Roster(c *gin.Context) {
	id := c.Param("id")
	var table roster.Table
	var mode string
	if c.Request.Method != http.MethodDelete {
		event, err := h.Boards.Event(id)
		if err != nil {
			failure(c, err)
			return
		}
		mode = event.Mode
		table, err = upload(c, mode)
		if err != nil {
			failure(c, err)
			return
		}
	}
	if c.Request.Method == http.MethodPost {
		p, err := h.Boards.Preview(id, table, mode)
		result(c, p, err)
		return
	}
	e, err := h.Boards.SetRoster(id, table, mode)
	result(c, e, err)
}
